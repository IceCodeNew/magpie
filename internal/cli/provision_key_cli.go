package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/yetone/magpie/internal/access"
)

// provisionKeys makes and manages provision keys (#9999, access.Key's
// LibraryScopes), a pipeline's credential for the Library:
//
//	magpie provision-key [list]
//	magpie provision-key add <name> --scope library.instructions,library.skills [--any]
//	magpie provision-key scope <id> <scopes>    change what it may write
//	magpie provision-key reach <id> local|any   from this computer, or others too
//	magpie provision-key rotate|revoke|remove <id>
func provisionKeys(out io.Writer, args []string) error {
	usage := errors.New("usage: magpie provision-key list | add <name> --scope library.instructions,library.skills [--any] | scope <id> <scope>[,<scope>] | reach <id> local|any | rotate <id> | revoke <id> | remove <id>")
	if len(args) == 0 {
		args = []string{"list"}
	}
	access.MigrateLegacyLANKeyBestEffort()
	action, args := args[0], args[1:]
	switch action {
	case "list":
		if len(args) != 0 {
			return usage
		}
		return provisionKeyList(out)
	case "add":
		in, ok := provisionKeyFlags(args)
		if !ok {
			return usage
		}
		secret, err := access.Update("add-key", in)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, secret)
		return err
	}

	want := map[string]int{"scope": 2, "reach": 2, "rotate": 1, "revoke": 1, "remove": 1}[action]
	if want == 0 || len(args) != want {
		return usage
	}
	keys, err := access.List()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(keys, func(k access.Key) bool { return k.ID == args[0] && len(k.LibraryScopes) > 0 })
	if i < 0 {
		return fmt.Errorf("no provision key %s: magpie provision-key list shows their ids", args[0])
	}
	k := keys[i]
	in, do, said := access.Change{Key: k.ID}, "", ""
	switch action {
	case "scope":
		do, in.Library, in.LibraryScopes = "library-key", k.Library, strings.Split(args[1], ",")
		said = "scopes changed"
	case "reach":
		if args[1] != access.AdminLocal && args[1] != access.AdminAny {
			return usage
		}
		do, in.Library = "library-key", args[1]
		said = "reach changed"
	case "rotate":
		do = "rotate-key"
	case "revoke":
		do, said = "off-key", "revoked: it writes nothing until the app turns the key on again"
	case "remove":
		do, said = "remove-key", "removed"
	}
	secret, err := access.Update(do, in)
	if err != nil {
		return err
	}
	if action == "rotate" {
		_, err = fmt.Fprintln(out, secret)
	} else {
		_, err = fmt.Fprintf(out, "%s: %s\n", k.Name, said)
	}
	return err
}

// provisionKeyFlags reads add's arguments. The scopes have no default: what
// a pipeline may write is said when its key is made.
func provisionKeyFlags(args []string) (in access.Change, ok bool) {
	in.Library = access.AdminLocal
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--scope" && i+1 < len(args):
			i++
			in.LibraryScopes = strings.Split(args[i], ",")
		case args[i] == "--any":
			in.Library = access.AdminAny
		case strings.HasPrefix(args[i], "-") || in.Name != "":
			return in, false
		default:
			in.Name = args[i]
		}
	}
	return in, in.Name != "" && in.LibraryScopes != nil
}

func provisionKeyList(out io.Writer) error {
	keys, err := access.List()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tSTATE\tREACH\tSCOPES\tPROVISION KEY")
	for _, k := range keys {
		if len(k.LibraryScopes) == 0 {
			continue
		}
		state, reach := "enabled", k.Library
		if k.Off {
			state = "disabled"
		}
		if reach == "" {
			reach = "off"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", k.ID, strings.Join(strings.Fields(k.Name), " "), state, reach, strings.Join(k.LibraryScopes, ","), k.Masked)
	}
	return w.Flush()
}
