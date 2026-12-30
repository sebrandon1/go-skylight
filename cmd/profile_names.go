package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// annotationProfileFlag marks a flag that takes profile (category) IDs and
// also accepts profile names; resolveProfileFlags rewrites names to IDs.
const annotationProfileFlag = "skylight/profile"

// profileFlagHint is appended to the help of every profile flag.
const profileFlagHint = `profile ID or name, see "skylight profile list"`

// profileFlagVar registers a flag taking one profile ID or name.
func profileFlagVar(fs *pflag.FlagSet, p *string, name, usage string) {
	fs.StringVar(p, name, "", usage+" ("+profileFlagHint+")")
	_ = fs.SetAnnotation(name, annotationProfileFlag, []string{annotationTrue})
}

// profileSliceFlagVar registers a flag taking several profile IDs or names,
// repeatable or comma-separated.
func profileSliceFlagVar(fs *pflag.FlagSet, p *[]string, name, usage string) {
	fs.StringSliceVar(p, name, nil, usage+" ("+profileFlagHint+"s)")
	_ = fs.SetAnnotation(name, annotationProfileFlag, []string{annotationTrue})
}

// profileCategories memoizes ListCategories per client, so an invocation
// makes at most one call however many name flags it resolves and tables it
// renders.
var (
	profileCategories       []lib.Category
	profileCategoriesClient *lib.Client
)

func listCategoriesOnce(ctx context.Context, client *lib.Client) ([]lib.Category, error) {
	if profileCategoriesClient == client && profileCategories != nil {
		return profileCategories, nil
	}
	cats, err := client.ListCategories(ctx, frameID)
	if err != nil {
		return nil, err
	}
	if cats == nil {
		cats = []lib.Category{}
	}
	profileCategories, profileCategoriesClient = cats, client
	return cats, nil
}

func isNumericID(v string) bool {
	_, err := strconv.ParseUint(v, 10, 64)
	return err == nil
}

// resolveProfileFlags rewrites the names given to profile flags into IDs before
// RunE, so every command, its validation and its --dry-run output see IDs.
// All-digit values are IDs and cost no API call; names are matched exactly,
// ignoring case, against the frame's profiles, with one ListCategories call.
func resolveProfileFlags(cmd *cobra.Command) error {
	var flags []*pflag.Flag
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if f.Annotations[annotationProfileFlag] != nil && slicesContainName(flagValues(f)) {
			flags = append(flags, f)
		}
	})
	if len(flags) == 0 {
		return nil
	}
	if err := requireFrameID(); err != nil {
		return fmt.Errorf("resolving profile names: %w", err)
	}
	client, err := getClient()
	if err != nil {
		return err
	}
	cats, err := listCategoriesOnce(cmd.Context(), client)
	if err != nil {
		return fmt.Errorf("listing profiles to resolve names: %w", err)
	}
	for _, f := range flags {
		values := flagValues(f)
		ids := make([]string, len(values))
		for i, v := range values {
			if ids[i], err = resolveProfileName(v, cats); err != nil {
				return usageErrorf("--%s: %w", f.Name, err)
			}
			if dryRun && ids[i] != v {
				fmt.Fprintf(os.Stderr, "--%s %s: %s (%s)\n", f.Name, strings.TrimSpace(v), strings.TrimSpace(categoryLabel(ids[i], cats)), ids[i])
			}
		}
		if err := setFlagValues(f, ids); err != nil {
			return fmt.Errorf("--%s: %w", f.Name, err)
		}
	}
	return nil
}

// flagValues returns a string or string-slice flag's values.
func flagValues(f *pflag.Flag) []string {
	if sv, ok := f.Value.(pflag.SliceValue); ok {
		return sv.GetSlice()
	}
	return []string{f.Value.String()}
}

func setFlagValues(f *pflag.Flag, values []string) error {
	if sv, ok := f.Value.(pflag.SliceValue); ok {
		return sv.Replace(values)
	}
	return f.Value.Set(values[0])
}

func slicesContainName(values []string) bool {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && !isNumericID(v) {
			return true
		}
	}
	return false
}

// resolveProfileName returns the ID for v: v itself when it is empty or
// numeric, else the one category whose label equals v ignoring case.
func resolveProfileName(v string, cats []lib.Category) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || isNumericID(v) {
		return v, nil
	}
	var matches []string
	for _, c := range cats {
		if strings.EqualFold(strings.TrimSpace(c.Name), v) {
			matches = append(matches, c.ID)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		known := make([]string, 0, len(cats))
		for _, c := range cats {
			known = append(known, fmt.Sprintf("%s (%s)", c.Name, c.ID))
		}
		if len(known) == 0 {
			return "", fmt.Errorf("no profile named %q: this frame has no profiles", v)
		}
		return "", fmt.Errorf("no profile named %q. Profiles: %s", v, strings.Join(known, ", "))
	default:
		return "", fmt.Errorf("%q matches %d profiles: %s; use the ID", v, len(matches), strings.Join(matches, ", "))
	}
}

func categoryLabel(id string, cats []lib.Category) string {
	for _, c := range cats {
		if c.ID == id {
			return c.Name
		}
	}
	return id
}

// atoiIDs converts resolved profile IDs to the ints some API calls take.
func atoiIDs(ids []string) ([]int, error) {
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		n, err := strconv.Atoi(strings.TrimSpace(id))
		if err != nil {
			return nil, fmt.Errorf("%q is not a profile ID or name", id)
		}
		out = append(out, n)
	}
	return out, nil
}
