package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/yetone/magpie/internal/access"
)

func provisionKeys(out io.Writer, args []string) error {
	usage := errors.New("usage: magpie provision-key list | add <name> --scope library.instructions,library.skills [--any] | scope <id> <scope>[,<scope>] | reach <id> local|any | rotate <id> | revoke <id> | remove <id>")
	if len(args) == 0 {
		args = []string{"list"}
	}
	access.MigrateLegacyLANKeyBestEffort()
	action, args := args[0], args[1:]
	var in access.Change
	var do, name, said string
	if action == "add" {
		do, in.Library = "add-key", access.AdminLocal
		for i := 0; i < len(args); i++ {
			switch {
			case args[i] == "--scope" && i+1 < len(args):
				i++
				in.LibraryScopes = strings.Split(args[i], ",")
			case args[i] == "--any":
				in.Library = access.AdminAny
			case strings.HasPrefix(args[i], "-") || in.Name != "":
				return usage
			default:
				in.Name = args[i]
			}
		}
		if in.Name == "" || in.LibraryScopes == nil {
			return usage
		}
	} else {
		if n, ok := map[string]int{"list": 0, "scope": 2, "reach": 2, "rotate": 1, "revoke": 1, "remove": 1}[action]; !ok || len(args) != n {
			return usage
		}
		keys, err := access.List()
		if err != nil {
			return err
		}
		if action == "list" {
			w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME\tSTATE\tREACH\tSCOPES\tPROVISION KEY")
			for _, k := range keys {
				if len(k.LibraryScopes) > 0 {
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", k.ID, strings.Join(strings.Fields(k.Name), " "), map[bool]string{false: "enabled", true: "disabled"}[k.Off], cmp.Or(k.Library, "off"), strings.Join(k.LibraryScopes, ","), k.Masked)
				}
			}
			return w.Flush()
		}
		i := slices.IndexFunc(keys, func(k access.Key) bool { return k.ID == args[0] && len(k.LibraryScopes) > 0 })
		if i < 0 {
			return fmt.Errorf("no provision key %s: magpie provision-key list shows their ids", args[0])
		}
		k := keys[i]
		in.Key, name = k.ID, k.Name
		switch action {
		case "scope":
			do, in.Library, in.LibraryScopes, said = "library-key", k.Library, strings.Split(args[1], ","), "scopes changed"
		case "reach":
			if args[1] != access.AdminLocal && args[1] != access.AdminAny {
				return usage
			}
			do, in.Library, said = "library-key", args[1], "reach changed"
		case "rotate":
			do = "rotate-key"
		case "revoke":
			do, said = "off-key", "revoked: it writes nothing until the app turns the key on again"
		case "remove":
			do, said = "remove-key", "removed"
		}
	}
	secret, err := access.Update(do, in)
	if err != nil {
		return err
	}
	if said == "" {
		_, err = fmt.Fprintln(out, secret)
		return err
	}
	_, err = fmt.Fprintf(out, "%s: %s\n", name, said)
	return err
}
