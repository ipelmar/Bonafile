import { useCallback, useState } from 'react';

async function getContributors(contract, projectName) {
  const [addresses, changes] = await Promise.all([
    contract.getParticipants(projectName),
    contract.getChangesOrProposals(projectName, true),
  ]);
  const authors = await Promise.all(
    changes.map(cid => contract.getChangeMaker(projectName, cid)),
  );
  const counts = new Map();
  for (const author of authors) {
    const key = author.toLowerCase();
    counts.set(key, (counts.get(key) || 0) + 1);
  }
  return addresses.map(address => ({
    address,
    sendTo: 0,
    changesOrProposalsCount: counts.get(address.toLowerCase()) || 0,
  })).sort((a, b) => b.changesOrProposalsCount - a.changesOrProposalsCount || a.address.localeCompare(b.address));
}

export default function useTokenDistribution(contract, projectName, account) {
  const [distribution, setDistribution] = useState({
    addresses: [],
    myBalance: null,
    projectBalance: null,
  });

  const refresh = useCallback(async () => {
    const results = await Promise.all([
      contract.getLastDistriubtionTime(projectName),
      contract.getDistributionBalanceOf(account, projectName),
      contract.getBalance(account, projectName),
      contract.getPendingTokens(account, projectName),
      contract.getTotalTokens(projectName),
      contract.ClaimingInterval(),
    ]);
    const [lastDistributionTime, myBalance, projectBalance, myPendingTokens, totalTokens, timeLockInterval] =
      results.map(value => value.toNumber());
    const addresses = lastDistributionTime > Math.floor(Date.now() / 1000)
      ? await getContributors(contract, projectName)
      : [];

    setDistribution({
      addresses, myBalance, projectBalance, lastDistributionTime, myPendingTokens, totalTokens, timeLockInterval,
    });
  }, [contract, projectName, account]);

  function changeAmount(index, input) {
    const amount = Number(input);
    if (!Number.isSafeInteger(amount) || amount < 0) return;

    setDistribution(previous => {
      const contributor = previous.addresses[index];
      const balance = previous.myBalance + contributor.sendTo - amount;
      if (balance < 0) return previous;
      const addresses = previous.addresses.map((entry, i) =>
        i === index ? { ...entry, sendTo: amount } : entry,
      );
      return { ...previous, myBalance: balance, addresses };
    });
  }

  async function distribute() {
    const recipients = distribution.addresses.filter(({ sendTo }) => sendTo > 0);
    if (recipients.length === 0) return;
    const transaction = await contract.distribute(
      recipients.map(({ address }) => address),
      recipients.map(({ sendTo }) => sendTo),
      projectName,
    );
    await transaction.wait();
    await refresh();
  }

  async function claim() {
    const transaction = await contract.claimPendingTokens(projectName);
    await transaction.wait();
    await refresh();
  }

  async function start() {
    const transaction = await contract.startDistribution(projectName);
    await transaction.wait();
    await refresh();
  }

  return { distribution, refresh, changeAmount, distribute, claim, start };
}
