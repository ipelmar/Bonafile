import { expect, test, vi } from 'vitest';
import { loadProjectHistory } from './projectHistory';

test('shares one voting supply lookup across accepted and rebased changes', async () => {
  const contract = {
    getTotalTokens: vi.fn().mockResolvedValue(20n),
    getChangeMaker: vi.fn().mockResolvedValue('author'),
    isVoted: vi.fn().mockResolvedValue(true),
    getChangeVotes: vi.fn().mockResolvedValue(5n),
  };
  const readMetadata = vi.fn()
    .mockResolvedValueOnce({ info: { title: 'Base' } })
    .mockRejectedValueOnce(new Error('metadata offline'));
  const changes = await loadProjectHistory(contract, 'account', 'target',
    [['base'], ['replacement', 'source', 'original']], readMetadata);
  expect(contract.getTotalTokens).toHaveBeenCalledExactlyOnceWith('target');
  expect(contract.getChangeMaker).toHaveBeenNthCalledWith(1, 'target', 'base');
  expect(contract.getChangeMaker).toHaveBeenNthCalledWith(2, 'source', 'original');
  expect(contract.getChangeVotes).toHaveBeenNthCalledWith(2, 'replacement', false, 'target');
  expect(changes).toEqual([
    { cid: 'base', title: 'Base', changeMaker: 'author', voted: true, votesToRemove: '25' },
    { cid: 'replacement', changeMaker: 'author', voted: true, votesToRemove: '25' },
  ]);
});
