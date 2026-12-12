import { expect } from 'chai';
import { network } from 'hardhat';
import deployment from '../../ignition/modules/deploy.js';

const { ignition } = await network.create();

describe('Bonafile deployment', function () {
  it('deploys a repository whose history can only advance through review', async function () {
    const { tokenDistribution } = await ignition.deploy(deployment);
    await tokenDistribution.createProject('BaseCID', 'Demo');
    expect(await tokenDistribution.getChangesOrProposals('Demo', true)).to.deep.equal(['BaseCID']);
    expect(await tokenDistribution.getChangesOrProposals('Demo', false)).to.deep.equal([]);
    expect(await tokenDistribution.getTotalTokens('Demo')).to.equal(100n);
    await expect(tokenDistribution.uploadChangeProposal('PatchCID', 'Demo'))
      .to.be.revertedWith('Use commit or merge review');
    await expect(tokenDistribution.acceptChangeProposal('PatchCID', 'Demo'))
      .to.be.revertedWith('Use commit or merge review');
  });
});
