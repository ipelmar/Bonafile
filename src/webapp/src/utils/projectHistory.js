export async function loadProjectHistory(contract, account, projectName, references, readMetadata) {
  if (references.length === 0) return [];
  const totalTokens = Promise.resolve(contract.getTotalTokens(projectName)).then(Number);
  return Promise.all(references.map(async ([cid, authorBranch = projectName, originalCID = cid]) => {
    const [changeMaker, voted, votes, supply, metadata] = await Promise.all([
      contract.getChangeMaker(authorBranch, originalCID),
      contract.isVoted(account, cid, false, projectName),
      contract.getChangeVotes(cid, false, projectName),
      totalTokens,
      readMetadata(cid).catch(() => ({ info: {} })),
    ]);
    const votesToRemove = (100 * (Number(votes) / supply)).toString();
    return { ...metadata.info, cid, changeMaker, votesToRemove, voted };
  }));
}
