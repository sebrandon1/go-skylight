package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const flagMemberID = "member-id"

var (
	memberID    string
	memberEmail string
	memberRole  string
)

var memberCmd = &cobra.Command{
	Use:   "member",
	Short: "Household member access commands",
	Long: `Manage who has access to a Skylight frame and what they can do.

Roles are "member" and "sender_only" (the Skylight app's "Sender-only"
access level). Blocking removes a member's access; unblock restores it, and also
approves a pending access request.

--member-id is the member's user ID: the ID column from "skylight member list"
(not the membership_id shown in JSON output).

  skylight member list --output table
  skylight member invite --email grandma@example.com
  skylight member set-role --member-id 10121997 --role sender_only`,
}

var memberListCmd = &cobra.Command{
	Use:   subList,
	Short: "List household members and their access",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		members, err := client.ListMembers(cmd.Context(), frameID)
		if err != nil {
			return fmt.Errorf("listing members: %w", err)
		}
		printOutput(members)
		return nil
	},
}

var memberInviteCmd = &cobra.Command{
	Use:   "invite",
	Short: "Give an account access to the frame by email",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		email := strings.TrimSpace(memberEmail)
		if !strings.Contains(email, "@") {
			return errors.New("--email must be an email address")
		}
		if dryRun {
			printDryRun("invite %s to frame %s", email, frameID)
			return nil
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		m, err := client.InviteMember(cmd.Context(), frameID, email)
		if err != nil {
			return fmt.Errorf("inviting member: %w", err)
		}
		printMemberResult(m, "Member invited successfully")
		return nil
	},
}

var memberSetRoleCmd = &cobra.Command{
	Use:   "set-role",
	Short: "Change a member's role (member or sender_only)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		if err := validateMemberRole(memberRole); err != nil {
			return err
		}
		if dryRun {
			printDryRun("set member %s role to %s", memberID, memberRole)
			return nil
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		m, err := client.SetMemberRole(cmd.Context(), frameID, memberID, memberRole)
		if err != nil {
			return fmt.Errorf("setting member role: %w", err)
		}
		printMemberResult(m, "Member role updated successfully")
		return nil
	},
}

var memberBlockCmd = &cobra.Command{
	Use:   "block",
	Short: "Remove a member's access to the frame",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		if dryRun {
			printDryRun("block member %s", memberID)
			return nil
		}
		if ok, err := confirmAction(fmt.Sprintf("Block member %s from frame %s?", memberID, frameID)); !ok {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		if err := client.BlockMember(cmd.Context(), frameID, memberID); err != nil {
			return fmt.Errorf("blocking member: %w", err)
		}
		printSuccess("Member blocked successfully")
		return nil
	},
}

var memberUnblockCmd = &cobra.Command{
	Use:     "unblock",
	Aliases: []string{"approve"},
	Short:   "Restore a blocked member's access or approve a pending request",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		if dryRun {
			printDryRun("unblock member %s", memberID)
			return nil
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		m, err := client.ApproveMember(cmd.Context(), frameID, memberID)
		if err != nil {
			return fmt.Errorf("unblocking member: %w", err)
		}
		printMemberResult(m, "Member unblocked successfully")
		return nil
	},
}

// validateMemberRole accepts the roles set-role can assign.
func validateMemberRole(role string) error {
	switch role {
	case lib.MemberRoleMember, lib.MemberRoleSenderOnly:
		return nil
	case lib.MemberRoleOwner:
		return errors.New("--role owner is not supported: ownership is transferred in the Skylight app, not by changing a role")
	default:
		return fmt.Errorf("invalid --role %q: use %s or %s", role, lib.MemberRoleMember, lib.MemberRoleSenderOnly)
	}
}

// printMemberResult prints the member a mutation returned, or msg when the
// API answered without one.
func printMemberResult(m *lib.Member, msg string) {
	if m == nil {
		printSuccess(msg)
		return
	}
	printOutput([]lib.Member{*m})
}

func init() {
	memberCmd.AddCommand(memberListCmd)
	memberCmd.AddCommand(memberInviteCmd)
	memberCmd.AddCommand(memberSetRoleCmd)
	memberCmd.AddCommand(memberBlockCmd)
	memberCmd.AddCommand(memberUnblockCmd)

	memberInviteCmd.Flags().StringVar(&memberEmail, "email", "", "Email address of the account to invite")
	memberInviteCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	markFlagRequired(memberInviteCmd, "email")

	memberSetRoleCmd.Flags().StringVar(&memberID, flagMemberID, "", "Member user ID (ID column of member list)")
	memberSetRoleCmd.Flags().StringVar(&memberRole, "role", "", "New role: member or sender_only")
	memberSetRoleCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	markFlagRequired(memberSetRoleCmd, flagMemberID)
	markFlagRequired(memberSetRoleCmd, "role")

	memberBlockCmd.Flags().StringVar(&memberID, flagMemberID, "", "Member user ID (ID column of member list)")
	memberBlockCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	memberBlockCmd.Flags().BoolVar(&yes, "yes", false, "Skip confirmation prompt")
	markFlagRequired(memberBlockCmd, flagMemberID)

	memberUnblockCmd.Flags().StringVar(&memberID, flagMemberID, "", "Member user ID (ID column of member list)")
	memberUnblockCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	markFlagRequired(memberUnblockCmd, flagMemberID)
}
