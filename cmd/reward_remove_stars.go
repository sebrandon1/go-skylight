package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var (
	removeStarsAssignee string // profile ID or name; resolved to an ID before RunE
	removeStarsPoints   int
)

var rewardRemoveStarsCmd = &cobra.Command{
	Use:   "remove-stars",
	Short: "Remove stars from a user balance (admin only)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		assigneeID, _ := strconv.Atoi(removeStarsAssignee)
		if assigneeID <= 0 {
			return fmt.Errorf("--assignee-id must be a positive integer profile ID, or a profile name")
		}

		if removeStarsPoints <= 0 {
			return fmt.Errorf("--points must be a positive integer")
		}

		if dryRun {
			printDryRun("remove %d stars from assignee %d", removeStarsPoints, assigneeID)
			return nil
		}

		if ok, err := confirmAction(fmt.Sprintf("Remove %d stars from assignee %d?", removeStarsPoints, assigneeID)); !ok {
			return err
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		ctx := cmd.Context()
		if err := client.RemoveStars(ctx, frameID, assigneeID, removeStarsPoints); err != nil {
			return fmt.Errorf("removing stars: %w", err)
		}

		points, err := client.GetRewardPoints(ctx, frameID)
		if err != nil {
			return fmt.Errorf("fetching updated reward points: %w", err)
		}

		categories, err := client.ListCategories(ctx, frameID)
		if err != nil {
			return fmt.Errorf("listing categories: %w", err)
		}

		printOutput(resolveRewardPointNames(points, categories))
		return nil
	},
}

func init() {
	profileFlagVar(rewardRemoveStarsCmd.Flags(), &removeStarsAssignee, "assignee-id", "Profile to deduct from")
	rewardRemoveStarsCmd.Flags().IntVar(&removeStarsPoints, subPoints, 0, "Number of stars to remove")
	rewardRemoveStarsCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	rewardRemoveStarsCmd.Flags().BoolVar(&yes, "yes", false, "Skip confirmation prompt")
	markFlagRequired(rewardRemoveStarsCmd, "assignee-id")
	markFlagRequired(rewardRemoveStarsCmd, subPoints)
}
