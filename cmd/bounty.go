package cmd

import (
	"fmt"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

var (
	bountyTitle       string
	bountyPoints      int
	bountyAssigneeID  string
	bountyDueDate     string
	bountyRewardTitle string
	bountyEmojiIcon   string
	bountyRecurring   bool
	bountyChoreID     string
	bountyRewardID    string
	bountyAll         bool
	bountyAfter       string
	bountyBefore      string
)

var bountyCmd = &cobra.Command{
	Use:   "bounty",
	Short: "Bounty management (chore + reward pairs)",
	Long: `Create and manage bounties: a chore and a reward created together,
matched by point value so completing the chore earns exactly enough
points to redeem the paired reward.

  # Create a $10-point bounty due next Friday
  skylight bounty create --title "Wash the car" --points 10 --reward-title "Ice cream" --due-date 2026-06-05`,
}

func validateBountyDateRange() error {
	if bountyAfter != "" {
		if err := validateDate(bountyAfter); err != nil {
			return fmt.Errorf("--after: %w", err)
		}
	}
	if bountyBefore != "" {
		if err := validateDate(bountyBefore); err != nil {
			return fmt.Errorf("--before: %w", err)
		}
	}
	return nil
}

var bountyCreateCmd = &cobra.Command{
	Use:   subCreate,
	Short: "Create a bounty (chore + paired reward)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		if err := validateDate(bountyDueDate); err != nil {
			return err
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		bounty, err := client.CreateBounty(cmd.Context(), frameID, lib.BountyData{
			Title:       bountyTitle,
			Points:      bountyPoints,
			DueDate:     bountyDueDate,
			AssigneeID:  bountyAssigneeID,
			Recurring:   bountyRecurring,
			RewardTitle: bountyRewardTitle,
			EmojiIcon:   bountyEmojiIcon,
		})
		if err != nil {
			return fmt.Errorf("creating bounty: %w", err)
		}

		printOutput([]lib.Bounty{*bounty})
		return nil
	},
}

var bountyListCmd = &cobra.Command{
	Use:   subList,
	Short: "List bounties (matched chore+reward pairs)",
	Long: `List active bounties by matching pending chores with unredeemed rewards by point value.

By default, only chores due within the window yesterday → +1 month are shown.
Use --after and/or --before to widen the window and include overdue bounties:

  skylight bounty list --after 2026-08-01
  skylight bounty list --after 2026-08-01 --before 2026-10-31`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		if err := validateBountyDateRange(); err != nil {
			return err
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		bounties, err := client.ListBounties(cmd.Context(), frameID, lib.BountyListOptions{
			After:  bountyAfter,
			Before: bountyBefore,
		})
		if err != nil {
			return fmt.Errorf("listing bounties: %w", err)
		}

		printOutput(bounties)
		return nil
	},
}

var bountyDeleteCmd = &cobra.Command{
	Use:   subDelete,
	Short: "Delete a bounty (removes both the chore and the paired reward)",
	Long: `Delete a bounty by specifying its chore ID and reward ID.

Use --all to bulk-delete all matched bounties in a single command.
Combine with --after/--before to widen the date window when overdue bounties
are not visible in the default list (yesterday → +1 month):

  skylight bounty delete --all --dry-run
  skylight bounty delete --all --yes
  skylight bounty delete --all --after 2026-08-01 --yes`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		if bountyAll {
			return runBountyDeleteAll(cmd)
		}

		if bountyChoreID == "" || bountyRewardID == "" {
			return fmt.Errorf("--chore-id and --reward-id are required (or use --all to bulk-delete)")
		}

		if dryRun {
			printDryRun("delete bounty (chore %s + reward %s)", bountyChoreID, bountyRewardID)
			return nil
		}

		if ok, err := confirmAction(fmt.Sprintf("Delete bounty (chore %s + reward %s)?", bountyChoreID, bountyRewardID)); !ok {
			return err
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		if err := client.DeleteBounty(cmd.Context(), frameID, bountyChoreID, bountyRewardID); err != nil {
			return fmt.Errorf("deleting bounty: %w", err)
		}

		printSuccess("Bounty deleted successfully")
		return nil
	},
}

func runBountyDeleteAll(cmd *cobra.Command) error {
	if err := validateBountyDateRange(); err != nil {
		return err
	}

	client, err := getClient()
	if err != nil {
		return err
	}

	bounties, err := client.ListBounties(cmd.Context(), frameID, lib.BountyListOptions{
		After:  bountyAfter,
		Before: bountyBefore,
	})
	if err != nil {
		return fmt.Errorf("listing bounties: %w", err)
	}

	if len(bounties) == 0 {
		printSuccess("No bounties found to delete")
		return nil
	}

	if dryRun {
		for _, b := range bounties {
			printDryRun("delete bounty %q (chore %s + reward %s)", b.Chore.Title, b.Chore.ID, b.Reward.ID)
		}
		return nil
	}

	if ok, err := confirmAction(fmt.Sprintf("Delete all %d bounties?", len(bounties))); !ok {
		return err
	}

	deleted := 0
	for _, b := range bounties {
		if err := client.DeleteBounty(cmd.Context(), frameID, b.Chore.ID, b.Reward.ID); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "WARNING: failed to delete bounty %q: %v\n", b.Chore.Title, err)
			continue
		}
		deleted++
	}

	printSuccessf("Deleted %d/%d bounties", deleted, len(bounties))
	if failed := len(bounties) - deleted; failed > 0 {
		return newPartialError(deleted, len(bounties), fmt.Errorf("%d of %d bounties could not be deleted", failed, len(bounties)))
	}
	return nil
}

var bountyUpdateCmd = &cobra.Command{
	Use:   subUpdate,
	Short: "Update a bounty's chore and paired reward",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		if cmd.Flags().Changed("due-date") {
			if err := validateDate(bountyDueDate); err != nil {
				return err
			}
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		data := lib.BountyData{}
		if cmd.Flags().Changed(subTitle) {
			data.Title = bountyTitle
		}
		if cmd.Flags().Changed("reward-title") {
			data.RewardTitle = bountyRewardTitle
		}
		if cmd.Flags().Changed(subPoints) {
			data.Points = bountyPoints
		}
		if cmd.Flags().Changed("due-date") {
			data.DueDate = bountyDueDate
		}
		if cmd.Flags().Changed("emoji-icon") {
			data.EmojiIcon = bountyEmojiIcon
		}

		bounty, err := client.UpdateBounty(cmd.Context(), frameID, bountyChoreID, bountyRewardID, data)
		if err != nil {
			return fmt.Errorf("updating bounty: %w", err)
		}

		printOutput([]lib.Bounty{*bounty})
		return nil
	},
}

func init() {
	bountyCmd.AddCommand(bountyCreateCmd)
	bountyCmd.AddCommand(bountyListCmd)
	bountyCmd.AddCommand(bountyDeleteCmd)
	bountyCmd.AddCommand(bountyUpdateCmd)

	bountyCreateCmd.Flags().StringVar(&bountyTitle, subTitle, "", "Chore title")
	bountyCreateCmd.Flags().IntVar(&bountyPoints, subPoints, 0, "Point value for chore and reward")
	profileFlagVar(bountyCreateCmd.Flags(), &bountyAssigneeID, "assignee-id", "Assignee ID")
	dateFlagVar(bountyCreateCmd.Flags(), &bountyDueDate, "due-date", "Due date (YYYY-MM-DD)")
	bountyCreateCmd.Flags().StringVar(&bountyRewardTitle, "reward-title", "", "Reward title")
	bountyCreateCmd.Flags().StringVar(&bountyEmojiIcon, "emoji-icon", "", "Reward emoji icon")
	bountyCreateCmd.Flags().BoolVar(&bountyRecurring, "recurring", false, "Make chore recurring")
	markFlagRequired(bountyCreateCmd, subTitle)
	markFlagRequired(bountyCreateCmd, subPoints)
	markFlagRequired(bountyCreateCmd, "reward-title")

	dateFlagVar(bountyListCmd.Flags(), &bountyAfter, "after", "Only include chores due after this date (YYYY-MM-DD); overrides default window")
	dateFlagVar(bountyListCmd.Flags(), &bountyBefore, "before", "Only include chores due before this date (YYYY-MM-DD); overrides default window")

	bountyDeleteCmd.Flags().StringVar(&bountyChoreID, "chore-id", "", "Chore ID of the bounty (required without --all)")
	bountyDeleteCmd.Flags().StringVar(&bountyRewardID, "reward-id", "", "Reward ID of the bounty (required without --all)")
	bountyDeleteCmd.Flags().BoolVar(&bountyAll, "all", false, "Delete all matched bounties (lists then bulk-deletes)")
	dateFlagVar(bountyDeleteCmd.Flags(), &bountyAfter, "after", "With --all: only include chores due after this date (YYYY-MM-DD)")
	dateFlagVar(bountyDeleteCmd.Flags(), &bountyBefore, "before", "With --all: only include chores due before this date (YYYY-MM-DD)")
	bountyDeleteCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	bountyDeleteCmd.Flags().BoolVar(&yes, "yes", false, "Skip confirmation prompt")

	bountyUpdateCmd.Flags().StringVar(&bountyChoreID, "chore-id", "", "Chore ID of the bounty")
	bountyUpdateCmd.Flags().StringVar(&bountyRewardID, "reward-id", "", "Reward ID of the bounty")
	bountyUpdateCmd.Flags().StringVar(&bountyTitle, subTitle, "", "New chore title")
	bountyUpdateCmd.Flags().StringVar(&bountyRewardTitle, "reward-title", "", "New reward title")
	bountyUpdateCmd.Flags().IntVar(&bountyPoints, subPoints, 0, "New point value for chore and reward")
	dateFlagVar(bountyUpdateCmd.Flags(), &bountyDueDate, "due-date", "New due date (YYYY-MM-DD)")
	bountyUpdateCmd.Flags().StringVar(&bountyEmojiIcon, "emoji-icon", "", "New reward emoji icon")
	markFlagRequired(bountyUpdateCmd, "chore-id")
	markFlagRequired(bountyUpdateCmd, "reward-id")
}
