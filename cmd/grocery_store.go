package cmd

import (
	"fmt"
	"strings"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const (
	providerInstacart = "instacart"
	flagRetailer      = "retailer"
	flagPostalCode    = "postal-code"
	flagStoreID       = "store-id"
	flagListID        = "list-id"
)

var (
	groceryProvider      string
	groceryStoreRetailer string
	groceryPostalCode    string
	groceryStoreID       string
)

var groceryStoresCmd = &cobra.Command{
	Use:   "stores",
	Short: "Find a retailer's stores near a postal code (Walmart, beta)",
	Long: `List a retailer's stores near a postal code, nearest first. Save one with
"grocery store-preference set" before "grocery order --provider walmart".

  skylight grocery stores --retailer walmart --postal-code 10001 -o table`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		stores, err := client.ListGroceryStores(cmd.Context(), frameID, groceryStoreRetailer, groceryPostalCode)
		if err != nil {
			return fmt.Errorf("listing grocery stores: %w", err)
		}

		printOutput(stores)
		return nil
	},
}

var groceryStorePrefCmd = &cobra.Command{
	Use:   "store-preference",
	Short: "Show the household's saved store for a retailer (Walmart, beta)",
	Long: `Show the store the household has saved for a retailer. "grocery order
--provider walmart" requires one: Walmart item matching and the cart handoff
both use the saved store.

  skylight grocery store-preference --retailer walmart
  skylight grocery store-preference set --retailer walmart --postal-code 10001 --store-id 3520`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		pref, err := client.GetGroceryStorePreference(cmd.Context(), frameID, groceryStoreRetailer)
		if err != nil {
			return fmt.Errorf("getting grocery store preference: %w", err)
		}
		if pref == nil {
			fmt.Printf("No %s store preference set\n", groceryStoreRetailer)
			return nil
		}

		printOutput(pref)
		return nil
	},
}

var groceryStorePrefSetCmd = &cobra.Command{
	Use:   subSet,
	Short: "Save the household's store for a retailer",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		data := lib.GroceryStorePreferenceData{
			Retailer:            groceryStoreRetailer,
			HouseholdPostalCode: groceryPostalCode,
			StoreID:             groceryStoreID,
		}
		if dryRun {
			printDryRun("save %s store %s (postal code %s) as the household's store", data.Retailer, data.StoreID, data.HouseholdPostalCode)
			return nil
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		pref, err := client.SetGroceryStorePreference(cmd.Context(), frameID, data)
		if err != nil {
			return fmt.Errorf("setting grocery store preference: %w", err)
		}

		printOutput(pref)
		return nil
	},
}

// walmartOrderResult is the output of "grocery order --provider walmart".
type walmartOrderResult struct {
	Provider  string                   `json:"provider"`
	ListID    string                   `json:"list_id"`
	Store     lib.GroceryMatchStore    `json:"store"`
	URL       string                   `json:"url"`
	Items     []lib.GroceryHandoffItem `json:"items"`
	Matched   []lib.GroceryItemMatch   `json:"matched"`
	Unmatched []lib.GroceryItemMatch   `json:"unmatched"`
}

// runGroceryOrder dispatches "grocery order" on --provider.
func runGroceryOrder(cmd *cobra.Command) error {
	switch strings.ToLower(groceryProvider) {
	case "", providerInstacart:
		return runInstacartOrder(cmd)
	case lib.RetailerWalmart:
		return runWalmartOrder(cmd)
	default:
		return fmt.Errorf("unknown provider %q: use %s or %s", groceryProvider, providerInstacart, lib.RetailerWalmart)
	}
}

func runInstacartOrder(cmd *cobra.Command) error {
	if dryRun {
		target := "Instacart"
		if groceryRetailer != "" {
			target = fmt.Sprintf("Instacart (retailer %s)", groceryRetailer)
		}
		printDryRun("send grocery list %s to %s", groceryListID, target)
		return nil
	}

	client, err := getClient()
	if err != nil {
		return err
	}

	url, err := client.OrderGroceryList(cmd.Context(), frameID, groceryListID, groceryRetailer)
	if err != nil {
		return fmt.Errorf("ordering grocery list: %w", err)
	}

	if url != "" {
		fmt.Printf("Order URL: %s\n", url)
	} else {
		printSuccess("Order submitted successfully")
	}
	return nil
}

// errNoWalmartStore explains how to save the Walmart store that item
// matching requires.
var errNoWalmartStore = fmt.Errorf("no Walmart store saved for this household: find one with " +
	`"skylight grocery stores --retailer walmart --postal-code ZIP", then save it with ` +
	`"skylight grocery store-preference set --retailer walmart --postal-code ZIP --store-id ID"`)

// groceryAPIError turns the grocery error codes that need a user action into
// a clear message, and wraps any other error with context.
func groceryAPIError(context string, err error) error {
	switch lib.APIErrorCode(err) {
	case lib.GroceryErrStorePreferenceMissing:
		return &explainedError{msg: errNoWalmartStore.Error(), err: err}
	case lib.GroceryErrListEmpty:
		return &explainedError{msg: fmt.Sprintf("grocery list %s has no items to order", groceryListID), err: err}
	}
	return fmt.Errorf("%s: %w", context, err)
}

// runWalmartOrder matches the list against the household's saved Walmart
// store and puts the matched products in a Walmart cart, as the Skylight
// app does. item_matches takes no store: it uses the saved one, and the
// handoff must name that same store, so there is no per-order store option.
func runWalmartOrder(cmd *cobra.Command) error {
	if groceryRetailer != "" {
		return fmt.Errorf("--retailer selects an Instacart retailer and is not used with --provider %s", lib.RetailerWalmart)
	}
	if dryRun {
		printDryRun("match the items of grocery list %s to products at the saved Walmart store, then send the matched products to a Walmart cart", groceryListID)
		return nil
	}

	client, err := getClient()
	if err != nil {
		return err
	}
	ctx := cmd.Context()

	matches, err := client.MatchGroceryItems(ctx, frameID, lib.RetailerWalmart, groceryListID)
	if err != nil {
		return groceryAPIError("matching grocery items", err)
	}
	unmatched := matches.Unmatched()
	items := matches.HandoffItems()
	if len(items) == 0 {
		return fmt.Errorf("no items on grocery list %s matched a Walmart product (%d unmatched: %s)",
			groceryListID, len(unmatched), strings.Join(itemLabels(unmatched), ", "))
	}

	handoff, err := client.CreateGroceryHandoff(ctx, frameID, lib.GroceryHandoffData{
		Retailer: lib.RetailerWalmart,
		StoreID:  matches.Store.StoreID,
		Items:    items,
	})
	if err != nil {
		return groceryAPIError("sending items to Walmart", err)
	}

	printOutput(&walmartOrderResult{
		Provider:  lib.RetailerWalmart,
		ListID:    groceryListID,
		Store:     matches.Store,
		URL:       handoff.URL,
		Items:     items,
		Matched:   matches.Matched(),
		Unmatched: unmatched,
	})
	return nil
}

func itemLabels(items []lib.GroceryItemMatch) []string {
	labels := make([]string, 0, len(items))
	for _, m := range items {
		label := m.Label
		if label == "" {
			label = "(item " + m.ListItemID + ")"
		}
		labels = append(labels, label)
	}
	return labels
}

func printGroceryStoresTable(stores []lib.GroceryStore) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tNAME\tADDRESS\tCITY\tSTATE\tPOSTAL CODE\tDISTANCE")
	for _, s := range stores {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%.2f %s\n", s.ID, s.Name, s.Address, s.City, s.State, s.PostalCode, s.Distance, s.DistanceUnit)
	}
	w.Flush()
}

func printGroceryStorePreferenceTable(p *lib.GroceryStorePreference) {
	w := newTableWriter()
	fmt.Fprintln(w, "RETAILER\tSTORE ID\tNAME\tADDRESS\tCITY\tSTATE\tPOSTAL CODE\tHOUSEHOLD POSTAL CODE")
	fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", p.Retailer, p.StoreID, p.Name, p.Address, p.City, p.State, p.PostalCode, p.HouseholdPostalCode)
	w.Flush()
}

// formatCents renders a price in cents as $x.xx, or "-" when unknown.
func formatCents(cents *int) string {
	if cents == nil {
		return "-"
	}
	return fmt.Sprintf("$%d.%02d", *cents/100, *cents%100)
}

func printWalmartOrderTable(r *walmartOrderResult) {
	fmt.Printf("Walmart cart URL: %s\n", r.URL)
	fmt.Printf("Matched %d item(s) at %s (store %s):\n", len(r.Matched), r.Store.Name, r.Store.StoreID)
	w := newTableWriter()
	fmt.Fprintln(w, "ITEM\tPRODUCT\tBRAND\tPRICE\tQTY")
	for _, m := range r.Matched {
		p := m.Product
		qty := p.Quantity
		if qty < 1 {
			qty = 1
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", m.Label, p.Name, p.Brand, formatCents(p.PriceCents), qty)
	}
	w.Flush()
	if len(r.Unmatched) > 0 {
		fmt.Printf("Not matched, add these on walmart.com by hand (%d):\n", len(r.Unmatched))
		for _, label := range itemLabels(r.Unmatched) {
			fmt.Printf("  - %s\n", label)
		}
	}
}

func init() {
	groceryCmd.AddCommand(groceryStoresCmd)
	groceryCmd.AddCommand(groceryStorePrefCmd)
	groceryStorePrefCmd.AddCommand(groceryStorePrefSetCmd)

	groceryStoresCmd.Flags().StringVar(&groceryStoreRetailer, flagRetailer, lib.RetailerWalmart, "Retailer (walmart)")
	groceryStoresCmd.Flags().StringVar(&groceryPostalCode, flagPostalCode, "", "Postal code to search near")
	markFlagRequired(groceryStoresCmd, flagPostalCode)

	groceryStorePrefCmd.Flags().StringVar(&groceryStoreRetailer, flagRetailer, lib.RetailerWalmart, "Retailer (walmart)")

	groceryStorePrefSetCmd.Flags().StringVar(&groceryStoreRetailer, flagRetailer, lib.RetailerWalmart, "Retailer (walmart)")
	groceryStorePrefSetCmd.Flags().StringVar(&groceryPostalCode, flagPostalCode, "", "Household postal code")
	groceryStorePrefSetCmd.Flags().StringVar(&groceryStoreID, flagStoreID, "", `Store ID (from "grocery stores")`)
	groceryStorePrefSetCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	markFlagRequired(groceryStorePrefSetCmd, flagPostalCode)
	markFlagRequired(groceryStorePrefSetCmd, flagStoreID)
}
