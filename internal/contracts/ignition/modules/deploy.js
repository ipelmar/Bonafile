const { buildModule } = require('@nomicfoundation/hardhat-ignition/modules');

module.exports = buildModule('BonafileRepositories', m => {
  const changes = m.contract('ChangesLibrary');
  const token = m.contract('ProjectsToken');
  const tokenDistribution = m.contract('RepositoryBranches', [token], {
    libraries: { ChangesLibrary: changes },
  });

  m.call(token, 'setProjectContract', [tokenDistribution]);
  return { tokenDistribution, token };
});
