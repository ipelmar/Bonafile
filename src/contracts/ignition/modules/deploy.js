import { buildModule } from '@nomicfoundation/hardhat-ignition/modules';

export default buildModule('BonafileRepositories', m => {
  const changes = m.contract('ChangesLibrary');
  const token = m.contract('ProjectsToken');
  const tokenDistribution = m.contract('RepositoryBranches', [token], {
    libraries: { ChangesLibrary: changes },
  });

  m.call(token, 'setProjectContract', [tokenDistribution]);
  return { tokenDistribution, token };
});
