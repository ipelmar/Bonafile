import { expect } from 'chai';
import { network } from 'hardhat';
import moduleDefinition from '../../ignition/modules/deploy.js';

const { ethers, ignition, networkHelpers } = await network.create();
const { loadFixture } = networkHelpers;

function historyHash(cids) {
  return ethers.keccak256(ethers.AbiCoder.defaultAbiCoder().encode(['string[]'], [Array.from(cids)]));
}

async function repository() {
  const [maintainer, reviewer, outsider] = await ethers.getSigners();
  const { tokenDistribution: project, token } = await ignition.deploy(moduleDefinition);
  await project.createProject('BaseCID', 'Demo');
  await project.createBranch('Demo', 'feature');
  for (const branch of ['Demo', 'Demo@feature']) {
    await token.safeTransferFrom(maintainer.address, reviewer.address, await project.NameToID(branch), 60n, '0x');
  }
  return { project, token, maintainer, reviewer, outsider };
}

describe('Repository reviews', function () {
  it('reviews a frozen rebase, retaining original parents, authors and competing review records', async function () {
    const { project, reviewer, maintainer } = await loadFixture(repository);
    const branch = 'Demo@feature';
    const base = ['BaseCID'];
    const original = [...base, 'Feature'];
    const upstream = [...base, 'Main'];
    for (const [name, cid] of [[branch, 'Feature'], ['Demo', 'Main']]) {
      await project.proposeBranchCommit(name, cid, historyHash(base));
      await project.connect(reviewer).voteForReview(name, cid, true);
    }
    const propose = rewritten => project.proposeRebase(branch, 'Demo', 'Plan', rewritten, historyHash(original), historyHash(upstream));
    await expect(project.connect(reviewer).proposeRebase(branch, 'Demo', 'Plan', ['D'], historyHash(original), historyHash(upstream)))
      .to.be.revertedWith('Only the branch maintainer can propose commits');
    await expect(propose([])).to.be.revertedWith('Invalid replay length');
    await expect(propose(['Main'])).to.be.revertedWith('Invalid or duplicate CID');
    await project.proposeBranchCommit(branch, 'Other', historyHash(original));
    await propose(['Replayed']);
    await project.voteForReview(branch, 'Plan', true);
    expect((await project.getReview(branch, 'Plan', maintainer.address)).rebase).to.equal(true);
    expect(await project.getChangesOrProposals(branch, true)).to.deep.equal(original);
    const plan = await project.getRebase(branch, 'Plan');
    expect(plan.original).to.deep.equal(original);
    expect(plan.replacement).to.deep.equal([...upstream, 'Replayed']);
    await project.connect(reviewer).voteForReview(branch, 'Plan', true);
    expect(await project.getChangesOrProposals(branch, true)).to.deep.equal(plan.replacement);
    expect(await project.getChangesOrProposals(branch, false)).to.deep.equal(['Other']);
    expect((await project.getReview(branch, 'Other', reviewer.address)).stale).to.equal(true);
    expect(await project.getChangeMaker(branch, 'Replayed')).to.equal(maintainer.address);
    expect((await project.getCommitParents(branch, 'Replayed')).first).to.equal('Main');
    expect((await project.getCommitParents(branch, 'Feature')).first).to.equal('BaseCID');
  });

  it('requires independent commit and merge approvals', async function () {
    const { project, reviewer, outsider } = await loadFixture(repository);
    const base = historyHash(['BaseCID']);
    await project.proposeBranchCommit('Demo', 'DirectCID', base);
    await project.connect(reviewer).voteForReview('Demo', 'DirectCID', true);
    expect(await project.getChangesOrProposals('Demo', true)).to.deep.equal(['BaseCID', 'DirectCID']);
    await expect(project.connect(reviewer).proposeBranchCommit('Demo@feature', 'DirectCID', base))
      .to.be.revertedWith('Only the branch maintainer can propose commits');
    await project.proposeBranchCommit('Demo@feature', 'CommitCID', base);
    expect(await project.getChangesOrProposals('Demo@feature', true)).to.deep.equal(['BaseCID']);
    expect(await project.getChangesOrProposals('Demo@feature', false)).to.deep.equal(['CommitCID']);
    expect((await project.getReview('Demo@feature', 'CommitCID', reviewer.address)).source).to.equal('');
    await expect(project.connect(outsider).voteForReview('Demo@feature', 'CommitCID', true))
      .to.be.revertedWith('Only target token holders can review');

    await project.connect(reviewer).voteForReview('Demo@feature', 'CommitCID', true);
    expect(await project.getChangesOrProposals('Demo@feature', true)).to.deep.equal(['BaseCID', 'CommitCID']);

    const source = historyHash(['BaseCID', 'CommitCID']);
    const target = historyHash(['BaseCID', 'DirectCID']);
    await project.proposeMerge({ source: 'Demo@feature', target: 'Demo', cid: 'MergeCID', sourceHash: source, targetHash: target });
    const review = await project.getReview('Demo', 'MergeCID', reviewer.address);
    expect(review.source).to.equal('Demo@feature');
    expect(review.approvals).to.equal(0n);
    expect(review.required).to.equal(51n);
    await expect(project.connect(reviewer).acceptReview('Demo', 'MergeCID'))
      .to.be.revertedWith('An approving target reviewer must accept');
    await project.connect(reviewer).voteForReview('Demo', 'MergeCID', true);
    expect(await project.getChangesOrProposals('Demo', true)).to.deep.equal(['BaseCID', 'DirectCID', 'MergeCID']);
    expect(await project.getChangesOrProposals('Demo@feature', true)).to.deep.equal(['BaseCID', 'CommitCID']);
    const checkpoint = await project.getMergeCheckpoint('Demo', 'Demo@feature');
    expect(checkpoint.sourceHash).to.equal(source);
    expect(checkpoint.mergeCID).to.equal('MergeCID');
  });

  it('pins the reviewed history and marks competing reviews stale', async function () {
    const { project, reviewer } = await loadFixture(repository);
    const base = historyHash(['BaseCID']);
    await expect(project.proposeBranchCommit('Demo@feature', 'StaleCID', ethers.ZeroHash))
      .to.be.revertedWith('Branch history changed');
    await project.proposeBranchCommit('Demo@feature', 'FirstCID', base);
    await project.proposeBranchCommit('Demo@feature', 'SecondCID', base);
    await project.connect(reviewer).voteForReview('Demo@feature', 'FirstCID', true);
    expect(await project.getChangesOrProposals('Demo@feature', true)).to.deep.equal(['BaseCID', 'FirstCID']);
    expect((await project.getReview('Demo@feature', 'SecondCID', reviewer.address)).stale).to.equal(true);
    await expect(project.connect(reviewer).voteForReview('Demo@feature', 'SecondCID', true))
      .to.be.revertedWith('Target changed; open a new review');

    const source = historyHash(['BaseCID', 'FirstCID']);
    await expect(project.proposeMerge({ source: 'Demo@feature', target: 'Demo', cid: 'StaleMerge', sourceHash: base, targetHash: base }))
      .to.be.revertedWith('Source history changed');
    await expect(project.proposeMerge({ source: 'Demo@feature', target: 'Demo', cid: 'StaleMerge', sourceHash: source, targetHash: ethers.ZeroHash }))
      .to.be.revertedWith('Target history changed');
  });

  it('forks accepted source history with independent ownership', async function () {
    const { project, token, outsider } = await loadFixture(repository);
    await expect(project.connect(outsider).createBranch('Demo', 'other'))
      .to.be.revertedWith('Only token holders can create branches');
    await project.connect(outsider).forkProject('Demo@feature', 'Fork');
    expect((await project.getOrigin('Fork')).isFork).to.equal(true);
    expect(await project.getChangesOrProposals('Fork', true)).to.deep.equal(['BaseCID']);
    expect(await project.getBalance(outsider.address, 'Fork')).to.equal(100n);
    expect(await project.getBalance(outsider.address, 'Demo')).to.equal(0n);
    expect(await project.getBranches('Demo')).to.deep.equal(['Demo@feature']);
    await expect(token.connect(outsider).mint(outsider.address, 0, 100n, '0x'))
      .to.be.revertedWith('Only the project contract can mint');
    await expect(project.forkProject('Demo', 'Demo')).to.be.revertedWith('Project already exists');
    await expect(project.getBranches('missing')).to.be.revertedWith('Project does not exist');
  });
});
