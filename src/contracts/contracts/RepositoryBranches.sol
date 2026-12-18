// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import "./MergeReview.sol";

/// Branches reuse the project voting interface under a qualified name.
/// The accepted history is copied at creation so branches and forks can diverge.
contract RepositoryBranches is MergeReview {
    using ChangesLibrary for ChangesLibrary.changesMap;

    struct Origin {
        string repository;
        string source;
        string sourceHead;
        bool isFork;
    }

    mapping(string => Origin) private origins;
    mapping(string => string[]) private branches;
    mapping(string => address) public branchMaintainer;
    event BranchCreated(string indexed repository, string branch, string source, string head);
    event RepositoryForked(string indexed source, string repository, string head);

    constructor(address tokenAddress) MergeReview(tokenAddress) {}

    function createProject(string memory cid, string memory name) public override {
        _validateLabel(name);
        super.createProject(cid, name);
    }

    function createBranch(string calldata source, string calldata branch) external ProjectExist(source) returns (string memory name) {
        _validateLabel(branch);
        require(keccak256(bytes(branch)) != keccak256("main"), "Reserved branch");
        require(token.balanceOf(msg.sender, NameToID[source]) > 0, "Only token holders can create branches");
        string memory repository = _repository(source);
        name = string.concat(repository, "@", branch);
        string memory head = _copyHistory(source, name);
        origins[name] = Origin(repository, source, head, false);
        branchMaintainer[name] = msg.sender;
        branches[repository].push(name);
        _initializeOwnership(publicProjects[NameToID[name]], name);
        emit BranchCreated(repository, name, source, head);
    }

    function forkProject(string calldata source, string calldata name) external ProjectExist(source) {
        _validateLabel(name);
        string memory head = _copyHistory(source, name);
        origins[name] = Origin(name, source, head, true);
        _initializeOwnership(publicProjects[NameToID[name]], name);
        emit RepositoryForked(source, name, head);
    }

    function proposeBranchCommit(string calldata branch, string calldata cid, bytes32 expectedHistory)
        external ProjectExist(branch)
    {
        _requireProposer(branch);
        _proposeCommit(branch, cid, expectedHistory);
    }

    function _requireProposer(string calldata branch) internal view override {
        address maintainer = branchMaintainer[branch];
        if (maintainer == address(0)) {
            require(token.balanceOf(msg.sender, NameToID[branch]) > 0, "Only project token holders can propose commits");
        } else {
            require(maintainer == msg.sender, "Only the branch maintainer can propose commits");
        }
    }

    function getBranches(string calldata name) external view ProjectExist(name) returns (string[] memory) {
        return branches[_repository(name)];
    }

    function getOrigin(string calldata name) external view ProjectExist(name) returns (Origin memory origin) {
        origin = origins[name];
        if (bytes(origin.repository).length == 0) origin.repository = name;
    }

    function _repository(string memory name) private view returns (string memory repository) {
        repository = origins[name].repository;
        if (bytes(repository).length == 0) return name;
    }

    function _copyHistory(string memory source, string memory name) private returns (string memory) {
        Project storage parent = publicProjects[NameToID[source]];
        string[] memory history = parent.changes.getChangesOrChangeProposals(true);
        address[] memory authors = new address[](history.length);
        string[] memory mergeParents = new string[](history.length);
        for (uint i; i < history.length; i++) {
            authors[i] = parent.changes.getChangeMaker(history[i]);
            (, mergeParents[i]) = parent.changes.getParents(history[i]);
        }
        _newProject(name).changes.initializeHistoryWithParents(history, authors, mergeParents);
        return history[history.length - 1];
    }

    function _validateLabel(string memory name) private pure {
        bytes memory label = bytes(name);
        require(label.length > 0 && label.length <= 60, "Invalid repository or branch name");
        require(label[0] != ".", "Invalid repository or branch name");
        for (uint i; i < label.length; i++) {
            bytes1 ch = label[i];
            require(
                (ch >= "a" && ch <= "z") || (ch >= "A" && ch <= "Z") ||
                (ch >= "0" && ch <= "9") || ch == "-" || ch == "_" || ch == "." || ch == " ",
                "Invalid repository or branch name"
            );
        }
    }
}
