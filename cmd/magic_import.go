package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const flagImportID = "import-id"

var (
	magicImportID          string
	magicImportText        string
	magicImportCategoryIDs []string
	magicImportURL         string
	magicImportEngine      string
	magicImportListID      string
	magicImportDraft       bool
	magicImportType        string
	magicImportIDs         []string
)

var magicImportCmd = &cobra.Command{
	Use:   "magic-import",
	Short: "Review and approve Magic Import drafts",
	Long: `Magic Import turns text, photos, emails and menu URLs into calendar events,
recipes, meals and list items. With drafts on (the default for "create"), the
parsed items wait for review: list the imports, show what one created, then
approve the items you want or undo the whole import.

  skylight magic-import create --text "Soccer practice every Tuesday at 5pm"
  skylight magic-import list
  skylight magic-import show --import-id 2117524
  skylight magic-import approve --import-id 2117524 --type events
  skylight magic-import undo --import-id 2117524`,
}

var magicImportListCmd = &cobra.Command{
	Use:   subList,
	Short: "List Magic Imports",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		imports, err := client.ListMagicImports(cmd.Context(), frameID)
		if err != nil {
			return fmt.Errorf("listing magic imports: %w", err)
		}
		printOutput(imports)
		return nil
	},
}

var magicImportShowCmd = &cobra.Command{
	Use:   subShow,
	Short: "Show a Magic Import, its drafts and the items it created",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		detail, err := getMagicImportDetail(cmd.Context(), client, magicImportID)
		if err != nil {
			return err
		}
		printOutput(detail)
		return nil
	},
}

var magicImportCreateCmd = &cobra.Command{
	Use:   subCreate,
	Short: "Start a Magic Import from text or a menu URL",
	Long: `Start a Magic Import from text, optionally with a menu or web page URL.
--engine picks the parser; the default, event_importer, turns text into
calendar events. Items are created as drafts unless --draft=false.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		if strings.TrimSpace(magicImportText) == "" && magicImportURL == "" {
			return errors.New("--text or --url is required")
		}
		data := lib.MagicImportData{
			Engine:      magicImportEngine,
			Text:        magicImportText,
			CategoryIDs: filterEmptyStrings(magicImportCategoryIDs),
			CreatedVia:  lib.DefaultMagicImportCreatedVia,
			ContentURL:  magicImportURL,
			ListID:      magicImportListID,
			DraftFirst:  magicImportDraft,
		}
		if dryRun {
			printDryRun("create magic import with engine %s (drafts: %t): %q", data.Engine, data.DraftFirst, data.Text)
			return nil
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		created, err := client.CreateMagicImport(cmd.Context(), frameID, data)
		if err != nil {
			return fmt.Errorf("creating magic import: %w", err)
		}
		printOutput([]lib.MagicImport{*created})
		return nil
	},
}

var magicImportApproveCmd = &cobra.Command{
	Use:   "approve",
	Short: "Approve a Magic Import's draft items",
	Long: `Approve draft items of one type. Without --ids, the drafts of that type
still awaiting approval are looked up and all of them are approved. With
--dry-run and no --ids, the drafts are still looked up (read-only) to show
what would be approved.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		kind := lib.MagicImportDraftKind(magicImportType)
		if err := validateEnum(magicImportType, magicImportKindNames()); err != nil {
			return fmt.Errorf("--type: %w", err)
		}
		ids := filterEmptyStrings(magicImportIDs)
		if len(ids) > 0 && dryRun {
			printDryRun("approve %d %s in magic import %s: %s", len(ids), kind, magicImportID, strings.Join(ids, ","))
			return nil
		}

		client, err := getClient()
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			ids, err = pendingDraftIDs(cmd.Context(), client, magicImportID, kind)
			if err != nil {
				return fmt.Errorf("listing drafts: %w", err)
			}
			if len(ids) == 0 {
				printSuccessf("No pending %s drafts in magic import %s\n", kind, magicImportID)
				return nil
			}
			if dryRun {
				printDryRun("approve %d %s in magic import %s: %s", len(ids), kind, magicImportID, strings.Join(ids, ","))
				return nil
			}
		}

		if err := client.ApproveMagicImportItems(cmd.Context(), frameID, magicImportID, kind, ids); err != nil {
			return fmt.Errorf("approving drafts: %w", err)
		}
		printSuccessf("Approved %d %s in magic import %s\n", len(ids), kind, magicImportID)
		return nil
	},
}

var magicImportUndoCmd = &cobra.Command{
	Use:   "undo",
	Short: "Undo a Magic Import, discarding its drafts",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		if dryRun {
			printDryRun("undo magic import %s", magicImportID)
			return nil
		}
		if ok, err := confirmAction(fmt.Sprintf("Undo magic import %s?", magicImportID)); !ok {
			return err
		}
		client, err := getClient()
		if err != nil {
			return err
		}
		if err := client.UndoMagicImport(cmd.Context(), frameID, magicImportID); err != nil {
			return fmt.Errorf("undoing magic import: %w", err)
		}
		printSuccess("Magic import undone")
		return nil
	},
}

func magicImportKindNames() []string {
	names := make([]string, len(lib.MagicImportDraftKinds))
	for i, k := range lib.MagicImportDraftKinds {
		names[i] = string(k)
	}
	return names
}

// getMagicImportDetail fetches an import with its created items and its
// drafts of every kind. A draft collection that answers 404 is left empty.
func getMagicImportDetail(ctx context.Context, client *lib.Client, id string) (*lib.MagicImportDetail, error) {
	frame, err := getFrameOrFail(ctx, client, frameID)
	if err != nil {
		return nil, err
	}
	imp, err := client.GetMagicImport(ctx, frameID, id)
	if err != nil {
		return nil, fmt.Errorf("getting magic import: %w", err)
	}
	d := &lib.MagicImportDetail{MagicImport: *imp}
	err = runConcurrent(
		func() (err error) {
			d.Items, err = client.ListMagicImportItems(ctx, frameID, id)
			return ignoreNotFound(err)
		},
		func() (err error) {
			d.DraftEvents, err = client.ListMagicImportDraftEvents(ctx, frameID, id, frame.TimeZone)
			return ignoreNotFound(err)
		},
		func() (err error) {
			d.DraftRecipes, err = client.ListMagicImportDraftRecipes(ctx, frameID, id)
			return ignoreNotFound(err)
		},
		func() (err error) {
			d.DraftMeals, err = client.ListMagicImportDraftMeals(ctx, frameID, id)
			return ignoreNotFound(err)
		},
		func() (err error) {
			d.DraftLists, err = client.ListMagicImportDraftLists(ctx, frameID, id)
			return ignoreNotFound(err)
		},
		func() (err error) {
			d.DraftListItems, err = client.ListMagicImportDraftListItems(ctx, frameID, id)
			return ignoreNotFound(err)
		},
	)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func ignoreNotFound(err error) error {
	if lib.IsNotFound(err) {
		return nil
	}
	return err
}

// pendingDraftIDs returns the IDs of the import's drafts of one kind that
// still need approval. Events are listed in the frame's time zone.
func pendingDraftIDs(ctx context.Context, client *lib.Client, id string, kind lib.MagicImportDraftKind) ([]string, error) {
	tz := ""
	if kind == lib.MagicImportEvents {
		frame, err := getFrameOrFail(ctx, client, frameID)
		if err != nil {
			return nil, err
		}
		tz = frame.TimeZone
	}
	return client.MagicImportPendingDraftIDs(ctx, frameID, id, kind, tz)
}

// formatImportTime renders an RFC 3339 timestamp in local time, or returns it unchanged.
func formatImportTime(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return s
}

// printMagicImportsTable never shows AttachmentPutURL (a presigned upload URL).
func printMagicImportsTable(imports []lib.MagicImport) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tCREATED\tENGINE\tSTATUS\tVIA\tITEMS")
	for i := range imports {
		m := &imports[i]
		items := "-"
		if n, ok := m.ItemCount(); ok {
			items = strconv.Itoa(n)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", m.ID, formatImportTime(m.CreatedAt), m.Engine, dashIfEmpty(m.Status), dashIfEmpty(m.CreatedVia), items)
	}
	w.Flush()
}

// draftRow is one line of the `magic-import show` drafts table.
type draftRow struct{ kind, id, status, title, when string }

func printMagicImportDetailTable(d *lib.MagicImportDetail) {
	printMagicImportsTable([]lib.MagicImport{d.MagicImport})

	var rows []draftRow
	for i := range d.DraftEvents {
		e := &d.DraftEvents[i]
		rows = append(rows, draftRow{"event", e.ID, e.Status, e.Title, formatImportTime(e.StartAt)})
	}
	for i := range d.DraftRecipes {
		r := &d.DraftRecipes[i]
		rows = append(rows, draftRow{"recipe", r.ID, r.Status, r.Title, ""})
	}
	for i := range d.DraftMeals {
		m := &d.DraftMeals[i]
		rows = append(rows, draftRow{"meal", m.ID, m.Status, m.Summary, m.Date})
	}
	for i := range d.DraftLists {
		l := &d.DraftLists[i]
		rows = append(rows, draftRow{"list", l.ID, l.Status, l.Title, ""})
	}
	for i := range d.DraftListItems {
		l := &d.DraftListItems[i]
		rows = append(rows, draftRow{"list-item", l.ID, l.Status, l.Title, ""})
	}
	fmt.Println("\nDrafts:")
	if len(rows) == 0 {
		fmt.Println("  (none)")
	} else {
		w := newTableWriter()
		fmt.Fprintln(w, "KIND\tID\tSTATUS\tWHEN\tTITLE")
		for _, r := range rows {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.kind, r.id, dashIfEmpty(r.status), dashIfEmpty(r.when), r.title)
		}
		w.Flush()
	}

	fmt.Println("\nCreated items:")
	if len(d.Items) == 0 {
		fmt.Println("  (none)")
		return
	}
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tCLASS\tLABEL\tSUB LABEL\tDESTROYED")
	for i := range d.Items {
		it := &d.Items[i]
		destroyed := boolNo
		if it.Destroyed {
			destroyed = boolYes
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", it.ID, dashIfEmpty(it.ClassName), it.Title, dashIfEmpty(it.SubLabel), destroyed)
	}
	w.Flush()
}

func init() {
	rootCmd.AddCommand(magicImportCmd)
	magicImportCmd.AddCommand(magicImportListCmd, magicImportShowCmd, magicImportCreateCmd, magicImportApproveCmd, magicImportUndoCmd)

	magicImportShowCmd.Flags().StringVar(&magicImportID, flagImportID, "", "Magic Import ID")
	markFlagRequired(magicImportShowCmd, flagImportID)

	magicImportCreateCmd.Flags().StringVar(&magicImportText, "text", "", "Text to parse")
	profileSliceFlagVar(magicImportCreateCmd.Flags(), &magicImportCategoryIDs, flagCategoryID, "Profile (category) IDs to assign imported events to (comma-separated)")
	magicImportCreateCmd.Flags().StringVar(&magicImportURL, "url", "", "Menu or web page URL to import")
	magicImportCreateCmd.Flags().StringVar(&magicImportEngine, "engine", lib.DefaultMagicImportEngine, "Import engine")
	magicImportCreateCmd.Flags().StringVar(&magicImportListID, "list-id", "", "Existing list to add items to (list engines)")
	magicImportCreateCmd.Flags().BoolVar(&magicImportDraft, "draft", true, "Create items as drafts to review and approve")
	magicImportCreateCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")

	magicImportApproveCmd.Flags().StringVar(&magicImportID, flagImportID, "", "Magic Import ID")
	magicImportApproveCmd.Flags().StringVar(&magicImportType, subType, "", "Draft type: "+strings.Join(magicImportKindNames(), ", "))
	magicImportApproveCmd.Flags().StringSliceVar(&magicImportIDs, "ids", nil, "Item IDs to approve (comma-separated; default: all pending drafts of --type)")
	magicImportApproveCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without approving")
	markFlagRequired(magicImportApproveCmd, flagImportID)
	markFlagRequired(magicImportApproveCmd, subType)

	magicImportUndoCmd.Flags().StringVar(&magicImportID, flagImportID, "", "Magic Import ID")
	magicImportUndoCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	magicImportUndoCmd.Flags().BoolVar(&yes, "yes", false, "Skip confirmation prompt")
	markFlagRequired(magicImportUndoCmd, flagImportID)
}
