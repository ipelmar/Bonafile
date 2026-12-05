import { PixelPanel, PixelButton } from './PixelUI';
import React, { useCallback, useEffect, useState } from 'react';
import { ethers } from 'ethers';
import { useNavigate } from 'react-router-dom';
import { localAPI } from '../utils/localAPI';
import PixelIcon from './PixelIcon';

function ReviewList({ title, reviews, canReview, busy, onVote, onPreview }) {
  return (
    <section className='worktree-list'>
      <h3>{title} ({reviews.length})</h3>
      {reviews.length === 0 && <p>No pending {title.toLowerCase()}</p>}
      <ul>
        {reviews.map(review => {
          const eligible = canReview && !review.stale;
          return (
            <PixelPanel as='li' className='review-card' key={review.cid}>
              <strong>{review.title || review.cid}</strong>
              {review.source && <p>From {review.source}</p>}
              {review.description && <p className='worktree-description'>{review.description}</p>}
              <p>{review.approvals.toString()} of {review.required.toString()} voting power required</p>
              {review.stale && <p role='status'>Target history changed. This request needs a new review.</p>}
              {!review.stale && <p>Any branch token holder can approve. A majority accepts automatically.</p>}
              <div className='worktree-actions'>
                {!review.stale && <PixelButton type='button' onClick={() => onPreview(review.cid)}>Preview changes</PixelButton>}
                {eligible && (
                  <PixelButton type='button' disabled={busy} onClick={() => onVote(review)}>
                    {review.voted ? 'Withdraw approval' : 'Approve'}
                  </PixelButton>
                )}
              </div>
            </PixelPanel>
          );
        })}
      </ul>
    </section>
  );
}

export default function ReviewQueues({ name, contract, account, refreshKey, onAccepted }) {
  const navigate = useNavigate();
  const [reviews, setReviews] = useState([]);
  const [canReview, setCanReview] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [recipient, setRecipient] = useState('');

  const refresh = useCallback(async () => {
    const [cids, balance] = await Promise.all([
      contract.getChangesOrProposals(name, false),
      contract.getBalance(account, name),
    ]);
    const records = await Promise.all(cids.map(async cid => {
      const [review, metadata] = await Promise.all([
        contract.getReview(name, cid, account),
        localAPI('get_patch_info', { patch: cid }).catch(() => ({ info: {} })),
      ]);
      const { source, proposer, approvals, required, voted, stale } = review;
      return { cid, ...metadata.info, source, proposer, approvals, required, voted, stale };
    }));
    setCanReview(balance.gt(0));
    setReviews(records);
  }, [name, contract, account]);

  useEffect(() => {
    setLoading(true);
    refresh().catch(error => setError(error.reason || error.message)).finally(() => setLoading(false));
  }, [refresh, refreshKey]);

  async function run(action) {
    setBusy(true);
    setError('');
    try {
      await action();
    } catch (error) {
      setError(error.reason || error.message);
    } finally {
      try { await refresh(); }
      catch (error) { setError(error.reason || error.message); }
      setBusy(false);
    }
  }

  const actions = {
    canReview, busy,
    onPreview: cid => navigate(`/project/${encodeURIComponent(name)}/changeProposal/${cid}`),
    onVote: review => run(async () => {
      const transaction = await contract.voteForReview(name, review.cid, !review.voted);
      await transaction.wait();
      if (!review.voted) {
        const status = await contract.getReview(name, review.cid, account);
        if (status.merged) {
          try {
            await localAPI('accept_change', { name, patch: review.cid });
          } catch (error) {
            onAccepted();
            throw new Error(`Accepted on-chain. Update the local checkout: ${error.message}`);
          }
          onAccepted();
        }
      }
    }),
  };

  function shareToken(event) {
    event.preventDefault();
    run(async () => {
      const to = ethers.utils.getAddress(recipient.trim());
      if (to.toLowerCase() === account.toLowerCase()) throw new Error('Choose a different reviewer account.');
      const token = new ethers.Contract(await contract.token(), [
        'function safeTransferFrom(address from,address to,uint256 id,uint256 value,bytes data)',
      ], contract.signer);
      const transaction = await token.safeTransferFrom(account, to, await contract.NameToID(name), 1, '0x');
      await transaction.wait();
      setRecipient('');
    });
  }

  return (
    <PixelPanel>
      <div className='worktree-heading'>
        <h2><PixelIcon name='team' size={23} /> Pending approvals</h2>
      </div>
      {error && <p role='alert' className='worktree-unstaged'>{error}</p>}
      {loading ? <p role='status'>Loading reviews…</p> : (
        <>
          <div className='review-columns'>
          <ReviewList title='Commit reviews' reviews={reviews.filter(review => !review.source)} {...actions} />
          <ReviewList title='Merge reviews' reviews={reviews.filter(review => review.source)} {...actions} />
          </div>
        </>
      )}
      {canReview && (
        <form className='worktree-actions' onSubmit={shareToken}>
          <p className='worktree-voting-help'>Your full branch balance counts as vote weight. Voting does not consume tokens.</p>
          <input aria-label='Reviewer wallet address' placeholder='Reviewer wallet address'
            value={recipient} onChange={event => setRecipient(event.target.value)} />
          <PixelButton type='submit' disabled={busy || !ethers.utils.isAddress(recipient.trim())}>
            Transfer 1 voting-power token
          </PixelButton>
        </form>
      )}
    </PixelPanel>
  );
}
