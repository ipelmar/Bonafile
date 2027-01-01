import { useEffect, useState } from 'react';
import { useWallet } from '../utils/WalletContext';

// Check the active deployment; a network failure is not evidence that a
// checkout is local-only. Keep local access available in either case.
export default function useSharedProject(name) {
  const { contract } = useWallet();
  const [result, setResult] = useState(null);
  useEffect(() => {
    if (!name || !contract) return;
    let active = true;
    Promise.resolve().then(() => contract.getChangesOrProposals(name, true))
      .then(() => { if (active) setResult({ name, contract, state: 'shared' }); })
      .catch(error => {
        if (active) setResult({ name, contract, state: error.reason === 'Project does not exist' ? 'local' : 'unavailable' });
      });
    return () => { active = false; };
  }, [name, contract]);
  if (!contract) return 'unavailable';
  return result?.name === name && result.contract === contract ? result.state : 'checking';
}
