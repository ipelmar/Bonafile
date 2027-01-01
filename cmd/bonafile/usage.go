package main

import (
	"fmt"
	"io"
)

func printUsage(out io.Writer) {
	style := styleFor(out)
	const border = "────────────────────────────────────────────────────────────────────────────"
	fmt.Fprintf(out, "%s\n%s\n", style.brand("◆  BONAFILE"), style.muted("   Decentralized project history · IPFS + Ethereum"))
	fmt.Fprintf(out, "%s\n%s\n\n", style.muted(border), style.heading("   Your code, your history, shared peer to peer."))
	fmt.Fprintf(out, "%s  bonafile [global flags] <command> [arguments]\n", style.heading("USAGE"))
	fmt.Fprintf(out, "   %s  %s\n\n", style.muted("Try"), style.brand("bonafile status   ·   bonafile services   ·   bonafile help"))
	fmt.Fprintf(out, "%s\n", style.heading("WORKSPACE"))
	fmt.Fprintln(out, `  settings [recovery on|off]  View or change local update recovery (default off)
  services                 Manage the local app and per-project IPFS seeding
  create [--private] <name> [folder]   Create a project locally and publish it on-chain
  snapshot [--commit CID | --proposal CID] <project> <history|list|readme|show PATH|diff|blame PATH|zip>
                           Browse or export accepted repository content
  clone <project-name>     Download a project into the current directory
  init <project> <folder>  Track an existing folder and store its base snapshot
  reset-local --confirm    Return local commits and staging to unstaged changes
  status                   Show staged, unstaged, and local commits for this checkout
  stage [paths…]           Stage paths in this checkout (use --all to stage everything)
  unstage [paths…]         Remove paths from the index (use --all to unstage everything)
  diff [--staged] [paths…] Show staged or unstaged unified line diffs
  diff --commit CID [path] Show an accepted commit's line diff
  blame <file>             Show line authors for the accepted file history
  restore [--staged]       Discard worktree edits or unstage selected changes
  update                   Bring the current branch up to accepted chain history
  commit                   Create a local commit from staged changes in this checkout
  branch                   List branches for this checkout
  branch create <name>     Create and switch to a feature branch
  branch fork <name>       Fork the current project into a new project
  rebase <branch>          Replay work onto a branch (--preview, --continue, --abort, --skip, --publish)
  reflog                   List saved revisions for rebase --restore N
  checkout <branch>        Switch to an accepted branch (also updates files)
  log                      Show local commits for this checkout`)
	fmt.Fprintf(out, "\n%s\n", style.heading("COLLABORATE"))
	fmt.Fprintln(out, `  publish                  Submit the oldest local commit for voting
  reviews                  List pending commit and merge reviews
  vote --approve <cid>     Vote on a pending review (or --withdraw)
  merge -m <title> <source> [target]  Propose merging branches`)
	fmt.Fprintf(out, "\n%s\n", style.heading("NETWORK & IDENTITY"))
	fmt.Fprintln(out, `  projects [--local]       List on-chain projects or local checkouts
  info [project]           Show project history and contributor summary
  contributors [project]   Show contributors and voting power
  distribution [action]    View or manage voting-token distribution
  wallet <action>          Create, import, or list encrypted local wallets
  ipfs add <file>          Store a file in IPFS and print its CID
  ipfs cat <cid>           Write an IPFS object to stdout
  version                  Print the CLI version`)
	fmt.Fprintf(out, "\n%s\n", style.heading("GLOBAL OPTIONS"))
	fmt.Fprintln(out, `  --ipfs-api URL           Kubo HTTP RPC base URL
  --stortor-socket PATH    StorTor Unix API socket
  --storage BACKEND       New project storage (ipfs or stortor)
  --chain-rpc URL          Ethereum JSON-RPC URL for reads and transactions
  --from ADDRESS           Wallet address for contract transactions
  --keystore DIR           Encrypted local wallet directory
  --projects DIR           Local project registry directory
  --timeout DURATION       Operation timeout
  --listen ADDRESS         Local web server address
  --web DIR                Web build directory
  --web-origins ORIGINS    IPFS site origins allowed to use this local API`)
	fmt.Fprintf(out, "\n%s\n", style.muted("  Use 'bonafile <command> --help' for options. Set NO_COLOR to disable color."))
	fmt.Fprintf(out, "%s\n", style.muted(border))
}
