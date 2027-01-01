import React from 'react';

export const guides = [
  {
    id: 'update-recovery', icon: 'sync', title: 'Update recovery settings',
    intro: 'Open Settings and enable Recover interrupted updates for additional protection against crashes during direct text updates.',
    points: [
      ['Performance', 'Off by default for faster updates. Enabling recovery forces extra disk writes and can noticeably slow updates, especially across many files.'],
      ['Local preference', 'This setting applies to this local Bonafile instance. It does not affect shared patches, accepted history, consensus, or other users. CLI users can run bonafile settings recovery on or bonafile settings recovery off.'],
      ['Recovery', 'When you reopen a project, Bonafile completes any pending journaled update. Conflicting local edits stop recovery and preserve the journal. Existing journals still recover after you switch the setting off.'],
      ['Coverage', 'Protection currently covers direct text updates. Branch switches and staged file replacements are not yet covered.'],
    ],
  },
  {
    id: 'seeding', icon: 'folder', title: 'Seeding with IPFS', wide: true,
    intro: 'The blockchain records patch IDs, called CIDs. IPFS stores the patches. Seeding keeps a copy pinned on your node so other peers can download it.',
    points: [
      ['In the browser', 'Local version shows whether this node is seeding. Use Seed project or Stop seeding; an offline or unavailable status is shown separately.'],
      ['In the terminal', <>In <code>bonafile services</code>, select a project or branch and press <kbd>Enter</kbd>. The Web app row seeds the site itself.</>],
      ['Keep it available', <>Press <kbd>q</kbd> to leave the menu. Keep a node with the full history online so others can download it.</>],
      ['Stop seeding', 'Toggle the row off to remove its managed pins. Cached and remote copies can remain available.'],
    ],
  },
  {
    id: 'availability', icon: 'next', title: 'Availability',
    intro: 'Open Storage availability on a project page, or press d on a row in Services.',
    points: [
      ['This node', 'The ID identifies your IPFS node. Each row is a commit object: two pinned objects do not mean two nodes.'],
      ['Pinned here', 'A pin keeps the data on this node. Unpinned roots can still be cached.'],
      ['Root missing', 'The root block is missing on this node. A peer may still have it.'],
      ['Find providers', <>Use Find providers or press <kbd>p</kbd> in Services. Remote counts exclude this node. Unchecked does not mean zero; a provider record does not guarantee a full download.</>],
    ],
  },
  {
    id: 'private', icon: 'lock', title: 'Private projects',
    intro: 'Choose Private during setup. The shared password protects project and branch names, files, and commit metadata on IPFS.',
    points: [
      ['Share and unlock', 'Send the project link and share the password separately. Anyone with the password can unlock it.'],
      ['Lock again', 'The project stays unlocked when you refresh the tab. Press Lock to clear the saved key. A lost password cannot be recovered.'],
      ['What stays visible', 'IDs and activity stay public. Local checkouts and ZIPs contain decrypted files.'],
    ],
  },
  {
    id: 'rebase', icon: 'rebase', title: 'Rebase',
    intro: 'Rebase replays commits onto a new base. Start with a clean checkout and preview the replay in Branches → Rebase.',
    points: [
      ['Update your own branch', 'Replay unpublished commits onto the branch’s latest accepted history.'],
      ['Rebase onto another branch', 'Prepare a shared history change, request review, then continue after approval. Unpublished commits stay local.'],
      ['Resolve a conflict', 'Keep the new base, take the replayed version, or use a file you edited. You can also skip or abort.'],
      ['Recover', <>Find a previous local revision in Reflog. An abort leaves submitted reviews on-chain.</>],
    ],
  },
  {
    id: 'sync', icon: 'sync', title: 'Sync and conflicts',
    intro: 'Open Sync in Development to apply accepted changes and send eligible local commits for review.',
    points: [
      ['Before you sync', 'Check incoming changes and local edits in the dialog.'],
      ['If files conflict', 'Choose Incoming, Keep local, or Delete for each conflicting path, then apply the update.'],
      ['After approval', 'Sync again to bring accepted changes into your working folder.'],
    ],
  },
  {
    id: 'local-changes', icon: 'edit', title: 'Local changes',
    intro: 'Use Development to choose what goes into your next commit.',
    points: [
      ['Ignore files', 'Nested .gitignore rules hide untracked files and folders from status and staging. Tracked files remain visible even if a rule matches them.'],
      ['Stage and commit', 'Select files or folders, stage them, then commit with a title and optional description.'],
      ['Amend or publish', 'Amend your latest unpublished commit or send the oldest eligible commit for review.'],
      ['Discard selected', 'In Choose files, discard selected unstaged edits to restore the staged version. Keep the recovery path shown in the result.'],
    ],
  },
  {
    id: 'branches', icon: 'branch', title: 'Branches and forks',
    intro: 'Use the Branches panel to create or switch branches.',
    points: [
      ['Checkout', 'Commit or restore pending edits, then choose a branch and press Checkout. This changes files in your local folder.'],
      ['New branch', 'Start another branch in the same repository.'],
      ['Fork', 'Copy accepted history to a new repository. Private forks keep the source password.'],
    ],
  },
  {
    id: 'reviews', icon: 'merge', title: 'Reviews and voting',
    intro: 'Commit, merge, and shared rebase proposals are listed under Pending approvals in Development.',
    points: [
      ['Preview and vote', 'Preview the changes, then vote with your power on the target branch.'],
      ['Approval', 'A proposal is accepted when it reaches the required majority. Voting power is your token balance; voting does not spend it.'],
      ['Distribution', 'Check the current round and claim your assigned voting tokens.'],
    ],
  },
  {
    id: 'local-services', icon: 'clock', title: 'Local app and checkouts',
    intro: 'Services runs the local app. Local checkouts live on your machine. Community projects come from the connected chain.',
    points: [
      ['Find a checkout', 'Home → Local checkouts has a searchable list. Shared entries open the repository; local-only entries open the working tree.'],
      ['Work locally', 'Choose Local checkout only when creating a project to work without publishing it on-chain.'],
      ['Clone to disk', <>In Local version, enter an existing parent folder and choose Clone checkout, or run <code>bonafile clone &lt;project-id&gt;</code> there. Seeding stays off unless you select Seed after cloning or use <code>--seed</code>.</>],
      ['Keep local access', 'If the repository cannot be checked, the list keeps local access available. Check your wallet network if shared history is missing.'],
    ],
  },
  {
    id: 'browse', icon: 'file', title: 'Files, README and history',
    intro: 'Browse the tree and open a file for a full-size preview, line diff or blame.',
    points: [
      ['Root README', 'README.md, README.markdown, README or README.txt appears below the tree. Names are case-insensitive; Markdown renders with links and images.'],
      ['Preview a commit', 'Open History for the title and description. Press the commit CID to browse that revision and its history without changing local files.'],
      ['Diff and blame', 'Diff lists added, changed and removed files for the selected commit. Blame shows line authors.'],
      ['Download ZIP', 'History → Download project ZIP exports the revision being viewed. Use Clone for a working checkout with Bonafile metadata.'],
    ],
  },
  {
    id: 'merge', icon: 'merge', title: 'Merge and resolve',
    intro: 'In Branches → Request a merge, choose a source branch to merge into the current target.',
    points: [
      ['Resolve files', 'Non-conflicting text changes combine automatically. For conflicts, choose the source, target, deletion, or edit your own result.'],
      ['Review the result', 'Compare both versions and the common ancestor. Resolve every file before requesting review, with an optional title and description.'],
      ['If a branch moves', 'The request checks both branch histories. If either changed, compare the latest revisions and resolve again. It cannot silently overwrite newer history.'],
      ['After acceptance', 'The merge needs voting approval. Sync your checkout to apply the accepted result to disk.'],
    ],
  },
  {
    id: 'recovery', icon: 'previous', title: 'Recovery and upgrades',
    intro: 'Keep your checkout’s .patches folder: it contains staging, local history and branch metadata.',
    points: [
      ['Undo local commits', 'Return local changes to unstaged keeps working files and on-chain proposals while clearing local commits and staging.'],
      ['Rebase recovery', 'Use Abort during a replay, or Reflog to restore a previous local revision.'],
      ['Install an update', <>Run <code>./scripts/install.sh</code>, then reload the app. A browser refresh alone does not rebuild the installed UI.</>],
      ['Cleanup scripts', <><code>./scripts/cleanup-app.sh</code> removes the app installation but preserves the local chain. <code>./scripts/cleanup.sh</code> also resets the chain; reinstall afterward.</>],
    ],
  },
  {
    id: 'cli', icon: 'commit', title: 'Terminal workflows',
    intro: 'The CLI supports Bonafile’s repository workflows too. Run working-tree commands from inside the checkout.',
    points: [
      ['Find a command', <>Run <code>bonafile help</code> for searchable help, or <code>bonafile &lt;command&gt; --help</code> for options.</>],
      ['Work and review', <><code>status</code>, <code>stage</code>, <code>commit</code> and <code>publish</code> prepare reviews. Use <code>reviews</code> and <code>vote</code> to participate.</>],
      ['Browse remotely', <><code>snapshot NAME readme</code> works outside a checkout. Use <code>--commit CID</code> or <code>--proposal CID</code> before NAME to inspect a specific revision.</>],
      ['Safe merges', <><code>merge --force-with-lease SOURCE_HASH:TARGET_HASH</code> checks both expected histories. It still requires the normal review vote.</>],
    ],
  },
];
