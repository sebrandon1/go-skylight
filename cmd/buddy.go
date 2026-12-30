package cmd

import (
	"fmt"
	"strings"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const (
	flagBuddyKind     = "kind"
	flagBuddyColor    = "color"
	flagBuddyHat      = "hat"
	flagBuddyShirt    = "shirt"
	flagBuddyPants    = "pants"
	flagBuddyShoes    = "shoes"
	flagAccessoryID   = "accessory-id"
	buddyAccessoryCmd = "accessories"
)

var (
	buddyCategoryID  string
	buddyKind        string
	buddyColor       string
	buddyHat         string
	buddyShirt       string
	buddyPants       string
	buddyShoes       string
	buddyAccessoryID int
)

var buddyCmd = &cobra.Command{
	Use:   "buddy",
	Short: "Manage a profile's Buddy character and accessories",
	Long: `Manage the Buddy character of a profile (category): its kind, color and
the accessories it wears, and the accessory shop where accessories are
unlocked with the profile's stars.

Every Buddy command takes --category-id, the ID of the profile (see
"category list" or "profile list").`,
}

var buddyCharacterCmd = &cobra.Command{
	Use:   "character",
	Short: "Show or change a profile's Buddy character",
}

var buddyCharacterGetCmd = &cobra.Command{
	Use:   subGet,
	Short: "Show a profile's Buddy character (kind, color and accessories worn)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		ch, err := client.GetBuddyCharacter(cmd.Context(), frameID, buddyCategoryID)
		if err != nil {
			return fmt.Errorf("getting buddy character: %w", err)
		}
		printOutput(ch)
		return nil
	},
}

var buddyCharacterSetCmd = &cobra.Command{
	Use:   subSet,
	Short: "Change a profile's Buddy character kind, color or accessories",
	Long: fmt.Sprintf(`Change a profile's Buddy character. Only the flags you pass are sent.

  --kind   one of: %s
  --color  one of: %s

The accessory flags (--hat, --shirt, --pants, --shoes) take an accessory key
from "buddy accessories", or "none" to clear the slot. The API rejects an
accessory the profile has not unlocked (for example "Hat has not been
unlocked").`,
		strings.Join(lib.BuddyCharacterKinds(), ", "), strings.Join(lib.BuddyCharacterColors(), ", ")),
	Example: `  skylight buddy character set --category-id 123 --kind robot --color lavender
  skylight buddy character set --category-id 123 --hat cap --shoes none`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		update := buddyCharacterUpdateFromFlags(cmd)
		if update.IsEmpty() {
			return fmt.Errorf("nothing to change: pass at least one of --%s, --%s, --%s, --%s, --%s, --%s",
				flagBuddyKind, flagBuddyColor, flagBuddyHat, flagBuddyShirt, flagBuddyPants, flagBuddyShoes)
		}
		if err := lib.ValidateBuddyCharacterUpdate(update); err != nil {
			return err
		}
		if dryRun {
			printDryRun("update buddy character of category %s: %s", buddyCategoryID, describeBuddyUpdate(update))
			return nil
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		ch, err := client.UpdateBuddyCharacter(cmd.Context(), frameID, buddyCategoryID, update)
		if err != nil {
			return fmt.Errorf("updating buddy character: %w", err)
		}
		printOutput(ch)
		return nil
	},
}

var buddyAccessoriesCmd = &cobra.Command{
	Use:   buddyAccessoryCmd,
	Short: "List a profile's Buddy accessories and star balance",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		acc, err := client.ListBuddyAccessories(cmd.Context(), frameID, buddyCategoryID)
		if err != nil {
			return fmt.Errorf("listing buddy accessories: %w", err)
		}
		printOutput(acc)
		return nil
	},
}

var buddyAccessoriesUnlockCmd = &cobra.Command{
	Use:   "unlock",
	Short: "Unlock a Buddy accessory for a profile (spends the profile's stars)",
	Long: `Unlock a Buddy accessory for a profile.

WARNING: unlocking spends the profile's stars (reward points). Check the
price and balance with "buddy accessories" first, or preview with --dry-run.`,
	Example: `  skylight buddy accessories unlock --category-id 123 --accessory-id 7`,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		if buddyAccessoryID <= 0 {
			return fmt.Errorf("--%s must be a positive accessory ID", flagAccessoryID)
		}
		if dryRun {
			printDryRun("unlock buddy accessory %d for category %s (spends stars)", buddyAccessoryID, buddyCategoryID)
			return nil
		}
		if ok, err := confirmAction(fmt.Sprintf("Unlock accessory %d for category %s? This spends the profile's stars.", buddyAccessoryID, buddyCategoryID)); !ok {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		pts, err := client.UnlockBuddyAccessory(cmd.Context(), frameID, buddyCategoryID, buddyAccessoryID)
		if err != nil {
			return fmt.Errorf("unlocking buddy accessory: %w", err)
		}
		printOutput(pts)
		return nil
	},
}

// buddyCharacterUpdateFromFlags builds a partial update from the flags that
// were explicitly set on cmd.
func buddyCharacterUpdateFromFlags(cmd *cobra.Command) lib.BuddyCharacterUpdate {
	var u lib.BuddyCharacterUpdate
	set := func(name, value string, dst **string) {
		if cmd.Flags().Changed(name) {
			v := value
			*dst = &v
		}
	}
	set(flagBuddyKind, buddyKind, &u.Kind)
	set(flagBuddyColor, buddyColor, &u.Color)
	set(flagBuddyHat, buddyHat, &u.HatKind)
	set(flagBuddyShirt, buddyShirt, &u.ShirtKind)
	set(flagBuddyPants, buddyPants, &u.PantsKind)
	set(flagBuddyShoes, buddyShoes, &u.ShoesKind)
	return u
}

func describeBuddyUpdate(u lib.BuddyCharacterUpdate) string {
	var parts []string
	add := func(name string, v *string) {
		if v != nil {
			parts = append(parts, name+"="+*v)
		}
	}
	add(flagBuddyKind, u.Kind)
	add(flagBuddyColor, u.Color)
	add(flagBuddyHat, u.HatKind)
	add(flagBuddyShirt, u.ShirtKind)
	add(flagBuddyPants, u.PantsKind)
	add(flagBuddyShoes, u.ShoesKind)
	return strings.Join(parts, ", ")
}

func init() {
	buddyCmd.AddCommand(buddyCharacterCmd)
	buddyCmd.AddCommand(buddyAccessoriesCmd)
	buddyCharacterCmd.AddCommand(buddyCharacterGetCmd)
	buddyCharacterCmd.AddCommand(buddyCharacterSetCmd)
	buddyAccessoriesCmd.AddCommand(buddyAccessoriesUnlockCmd)

	for _, c := range []*cobra.Command{buddyCharacterGetCmd, buddyCharacterSetCmd, buddyAccessoriesCmd, buddyAccessoriesUnlockCmd} {
		profileFlagVar(c.Flags(), &buddyCategoryID, flagCategoryID, "Profile (category) ID")
		markFlagRequired(c, flagCategoryID)
	}

	f := buddyCharacterSetCmd.Flags()
	f.StringVar(&buddyKind, flagBuddyKind, "", "Character kind: "+strings.Join(lib.BuddyCharacterKinds(), ", "))
	f.StringVar(&buddyColor, flagBuddyColor, "", "Character color: "+strings.Join(lib.BuddyCharacterColors(), ", "))
	f.StringVar(&buddyHat, flagBuddyHat, "", `Hat accessory key, or "none"`)
	f.StringVar(&buddyShirt, flagBuddyShirt, "", `Shirt (top) accessory key, or "none"`)
	f.StringVar(&buddyPants, flagBuddyPants, "", `Pants (bottoms) accessory key, or "none"`)
	f.StringVar(&buddyShoes, flagBuddyShoes, "", `Shoes accessory key, or "none"`)
	f.BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")

	u := buddyAccessoriesUnlockCmd.Flags()
	u.IntVar(&buddyAccessoryID, flagAccessoryID, 0, "Accessory ID to unlock (from \"buddy accessories\")")
	u.BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	u.BoolVar(&yes, "yes", false, "Skip confirmation prompt")
	markFlagRequired(buddyAccessoriesUnlockCmd, flagAccessoryID)
}
