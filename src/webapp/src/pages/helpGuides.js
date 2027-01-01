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
      ['Start seeding', <>In <code>bonafile services</code>, select a project or branch and press <kbd>Enter</kbd>. The Web app row seeds the site itself.</>],
      ['Keep it available', <>Press <kbd>q</kbd> to leave the menu. Keep a node with the full history online so others can download it.</>],
      ['Stop seeding', 'Toggle the row off to remove its managed pins. Cached and remote copies can remain available.'],
    ],
  },
  {
    id: 'availability', icon: 'next', title: 'Availability',
    intro: 'Open Storage availability on a project page, or press d on a row in Services.',
    points: [
      ['Pinned here', 'A pin keeps the data on this node. Unpinned roots can still be cached.'],
      ['Root missing', 'The root block is missing on this node. A peer may still have it.'],
      ['Find providers', <>Use Find providers or press <kbd>p</kbd> in Services. Counts can miss peers, and a provider record does not guarantee a full download.</>],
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
      ['Stage and commit', 'Select files or folders, stage them, then commit with a title and optional description.'],
      ['Amend or publish', 'Amend your latest unpublished commit or send the oldest eligible commit for review.'],
      ['Inspect changes', 'Use History for diffs and Blame for line authors.'],
    ],
  },
  {
    id: 'branches', icon: 'branch', title: 'Branches and forks',
    intro: 'Use the Branches panel to create or switch branches.',
    points: [
      ['Checkout', 'Commit or restore pending edits, then choose a branch and press Checkout.'],
      ['New branch', 'Start another branch in the same repository.'],
      ['Fork', 'Copy accepted history to a new repository. Private forks keep the source password.'],
    ],
  },
  {
    id: 'reviews', icon: 'merge', title: 'Reviews and voting',
    intro: 'Commit, merge, and shared rebase proposals are listed under Pending approvals in Development.',
    points: [
      ['Preview and vote', 'Preview the changes, then vote with your power on the target branch.'],
      ['Approval', 'A proposal is accepted when it reaches the required majority of voting power.'],
      ['Distribution', 'Check the current round and claim your assigned voting tokens.'],
    ],
  },
  {
    id: 'local-services', icon: 'clock', title: 'Local app and checkouts',
    intro: 'Services runs the local app. Local checkouts live on your machine. Community projects come from the connected chain.',
    points: [
      ['Clone a project', <>Run <code>bonafile clone &lt;project-id&gt;</code> for a checkout, or use Download in History for a ZIP.</>],
      ['Seed a clone', <>Open <code>bonafile services</code> from the directory where you cloned, select the project, and press Enter. Press <strong>r</strong> to refresh an open menu.</>],
      ['Switch networks', 'Check your wallet network if shared history is missing.'],
      ['Reinstall locally', <><code>./scripts/cleanup-app.sh</code> keeps the local chain. <code>./scripts/cleanup.sh</code> also resets it.</>],
    ],
  },
];
