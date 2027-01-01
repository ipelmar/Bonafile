package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

type helpEntry struct {
	group, command, summary, usage, example string
}

var helpEntries = []helpEntry{
	{"Workspace", "reset-local", "Return local commits and staging to unstaged changes.", "bonafile reset-local --confirm", "bonafile reset-local --confirm"},
	{"Workspace", "snapshot", "Browse or export accepted project files.", "bonafile snapshot [--commit CID | --proposal CID] <project> <history|list|readme|show PATH|diff|blame PATH|zip>", "bonafile snapshot notes readme"},
	{"Workspace", "services", "Manage the local app and project seeding.", "bonafile services", "bonafile services"},
	{"Workspace", "create", "Create and publish a project.", "bonafile create [--private] <name> [folder]", "bonafile create notes ./notes"},
	{"Workspace", "clone", "Download a project here; seeding stays off unless you pass --seed.", "bonafile clone <project-name>", "bonafile clone notes"},
	{"Workspace", "init", "Track an existing folder as a project.", "bonafile init <project> <folder>", "bonafile init notes ./notes"},
	{"Workspace", "status", "Show changes in the current checkout.", "bonafile status", "bonafile status"},
	{"Workspace", "stage", "Stage selected paths or everything.", "bonafile stage [paths…] [--all]", "bonafile stage src/main.go"},
	{"Workspace", "unstage", "Remove paths from the staging area.", "bonafile unstage [paths…] [--all]", "bonafile unstage --all"},
	{"Workspace", "diff", "Compare worktree, index, or a commit.", "bonafile diff [--staged] [paths…]", "bonafile diff --staged"},
	{"Workspace", "blame", "Show line authors for a file.", "bonafile blame <file>", "bonafile blame src/main.go"},
	{"Workspace", "restore", "Discard worktree edits or unstage changes.", "bonafile restore [--staged] [--all | paths…]", "bonafile restore --staged notes.md"},
	{"Workspace", "commit", "Create a local commit from staged changes.", "bonafile commit -m <title>", "bonafile commit -m 'Update notes'"},
	{"Workspace", "branch", "List, create, or fork branches.", "bonafile branch [create|fork] …", "bonafile branch create feature"},
	{"Workspace", "checkout", "Switch branch and update project files.", "bonafile checkout <branch>", "bonafile checkout main"},
	{"Workspace", "rebase", "Replay local work onto another branch.", "bonafile rebase <branch>", "bonafile rebase --preview main"},
	{"Workspace", "update", "Sync the checkout with accepted history.", "bonafile update", "bonafile update"},
	{"Workspace", "reflog", "List revisions saved during rebase.", "bonafile reflog", "bonafile reflog"},
	{"Workspace", "log", "Show local commits for this checkout.", "bonafile log", "bonafile log"},
	{"Collaborate", "publish", "Submit a local commit for voting.", "bonafile publish", "bonafile publish"},
	{"Collaborate", "reviews", "List pending commit and merge reviews.", "bonafile reviews", "bonafile reviews"},
	{"Collaborate", "vote", "Vote on a pending review.", "bonafile vote --approve <cid>", "bonafile vote --approve bafy…"},
	{"Collaborate", "merge", "Propose merging branches.", "bonafile merge -m <title> <source> [target]", "bonafile merge -m 'Docs update' docs main"},
	{"Network", "projects", "List on-chain projects.", "bonafile projects [--local]", "bonafile projects"},
	{"Network", "info", "Show project history and contributors.", "bonafile info [project]", "bonafile info notes"},
	{"Network", "contributors", "Show contributors and voting power.", "bonafile contributors [project]", "bonafile contributors notes"},
	{"Network", "distribution", "View or manage voting distribution.", "bonafile distribution [action]", "bonafile distribution"},
	{"Network", "wallet", "Manage encrypted local wallets.", "bonafile wallet <action>", "bonafile wallet accounts"},
	{"Network", "ipfs", "Add or retrieve IPFS content.", "bonafile ipfs <add|cat> …", "bonafile ipfs add archive.zip"},
	{"Network", "version", "Print the CLI version.", "bonafile version", "bonafile version"},
}

func runHelpBrowser(input *os.File, output io.Writer) error {
	reader := bufio.NewReader(input)
	restore, err := enableRawTerminal(input)
	if err != nil {
		return err
	}
	defer restore()

	query := ""
	group := "All"
	selected := 0
	for {
		matches := filterHelpEntries(query, group)
		if selected >= len(matches) {
			selected = len(matches) - 1
		}
		if selected < 0 {
			selected = 0
		}
		if err := drawHelpBrowser(output, matches, selected, query, group); err != nil {
			return err
		}
		key, err := readMenuKey(reader)
		if err != nil {
			return err
		}
		switch key {
		case 'q', 'Q':
			_, err := fmt.Fprintln(output, "\033[0m")
			return err
		case 'A':
			if selected > 0 {
				selected--
			}
		case 'B':
			if selected+1 < len(matches) {
				selected++
			}
		case '\t':
			groups := []string{"All", "Workspace", "Collaborate", "Network"}
			for i, item := range groups {
				if item == group {
					group = groups[(i+1)%len(groups)]
					break
				}
			}
			selected = 0
		case 127, 8:
			query = ""
			selected = 0
		case '/':
			query, err = readHelpSearch(reader, output, query)
			if err != nil {
				return err
			}
			selected = 0
		case '1', '2', '3', '4':
			groups := map[byte]string{'1': "All", '2': "Workspace", '3': "Collaborate", '4': "Network"}
			group = groups[key]
			selected = 0
		}
	}
}

func filterHelpEntries(query, group string) []helpEntry {
	var result []helpEntry
	query = strings.ToLower(strings.TrimSpace(query))
	for _, entry := range helpEntries {
		if group != "All" && entry.group != group {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(entry.command+" "+entry.summary+" "+entry.usage), query) {
			continue
		}
		result = append(result, entry)
	}
	return result
}

func drawHelpBrowser(output io.Writer, entries []helpEntry, selected int, query, group string) error {
	style := styleFor(output)
	_, err := fmt.Fprintf(output, "\033[H\033[2J%s   %s\n%s\n\n%s  %s   %s   %s\n%s  / search: %-24s  %s\n%s\n\n",
		style.brand("◆ BONAFILE"), style.muted("COMMAND CENTER"),
		style.muted("────────────────────────────────────────────────────────────────────────────"),
		style.heading("[1] All"), style.heading("[2] Workspace"), style.heading("[3] Collaborate"), style.heading("[4] Network"),
		style.muted("FILTER"), query, style.muted("Tab changes category"), style.muted("VIEW  "+group+"  ·  "+fmt.Sprintf("%d commands", len(entries))))
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		_, err = fmt.Fprintln(output, "  No commands match. Press / to search or Backspace to clear.")
		return err
	}
	const visibleRows = 7
	start := selected - visibleRows/2
	if start < 0 {
		start = 0
	}
	if start+visibleRows > len(entries) {
		start = max(0, len(entries)-visibleRows)
	}
	end := min(len(entries), start+visibleRows)
	if start > 0 {
		fmt.Fprintln(output, style.muted("  ↑ more"))
	}
	for i := start; i < end; i++ {
		entry := entries[i]
		marker, name := "  ", style.muted(entry.command)
		if i == selected {
			marker, name = "› ", style.brand(entry.command)
		}
		if _, err := fmt.Fprintf(output, "%s%-16s %s\n", marker, name, style.muted(entry.group)); err != nil {
			return err
		}
	}
	if end < len(entries) {
		fmt.Fprintln(output, style.muted("  ↓ more"))
	}
	entry := entries[selected]
	_, err = fmt.Fprintf(output, "\n%s\n  %s  %s\n\n%s\n  %s\n\n%s\n  %s\n\n%s\n",
		style.heading("DETAILS"), style.brand(entry.command), entry.summary,
		style.heading("USAGE"), style.success(entry.usage),
		style.heading("EXAMPLE"), style.muted(entry.example),
		style.muted("↑/↓ move   / search   Tab or 1–4 filter   q quit"))
	return err
}

func readHelpSearch(reader *bufio.Reader, output io.Writer, current string) (string, error) {
	query := []rune(current)
	style := styleFor(output)
	if _, err := fmt.Fprintf(output, "\n%s %s", style.heading("Search"), style.muted("(Enter to apply, Esc to cancel): ")); err != nil {
		return current, err
	}
	for {
		key, _, err := reader.ReadRune()
		if err != nil {
			return current, err
		}
		switch key {
		case '\r', '\n':
			return string(query), nil
		case 27:
			return current, nil
		case 127, 8:
			if len(query) > 0 {
				query = query[:len(query)-1]
			}
		default:
			if key >= 32 {
				query = append(query, key)
			}
		}
		if _, err := fmt.Fprintf(output, "\r%s %s%-48s", style.heading("Search"), style.brand(string(query)), " "); err != nil {
			return current, err
		}
	}
}
