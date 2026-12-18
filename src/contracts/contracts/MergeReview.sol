// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import "./TokenDistribution.sol";

/// Reviews commits, merge snapshots and replacement histories for rebases.
abstract contract MergeReview is TokenDistribution {
    using EnumerableSet for EnumerableSet.AddressSet;
    using ChangesLibrary for ChangesLibrary.changesMap;

    struct ReviewRequest {
        string source;
        string sourceHead;
        bytes32 sourceHash;
        bytes32 targetHash;
        uint256 sourceEpoch;
        uint256 sourceLength;
        address proposer;
        bool merged;
        EnumerableSet.AddressSet reviewers;
    }

    mapping(uint => mapping(string => ChangesLibrary.RebasePlan)) private rebases;
    event RebaseProposed(string indexed target, string indexed source, string cid);
    event RebaseAccepted(string indexed target, string indexed source, string cid);

    struct ReviewStatus {
        string source;
        address proposer;
        uint256 approvals;
        uint256 required;
        bool voted;
        bool stale;
        bool merged;
        bool rebase;
    }

    struct Checkpoint {
        bytes32 sourceHash;
        uint256 sourceLength;
        string mergeCID;
    }

    mapping(uint256 => mapping(string => ReviewRequest)) private reviews;
    mapping(uint256 => mapping(string => Checkpoint)) private checkpoints;
    mapping(uint256 => uint256) private epochs;
    mapping(uint256 => mapping(string => uint256)) private checkpointEpochs;

    event MergeProposed(string indexed target, string indexed source, string cid, address indexed proposer);
    event ReviewVote(string indexed target, string cid, address indexed voter, bool approved);
    event CommitProposed(string indexed branch, string cid, address indexed proposer);
    event CommitAccepted(string indexed branch, string cid, address indexed reviewer);
    event MergeAccepted(string indexed target, string indexed source, string cid, address indexed reviewer);

    constructor(address tokenAddress) TokenDistribution(tokenAddress) {}

    function uploadChangeProposal(string memory, string calldata) external pure override {
        revert("Use commit or merge review");
    }

    function acceptChangeProposal(string calldata, string calldata) external pure override {
        revert("Use commit or merge review");
    }

    function acceptRemoval(string calldata, string calldata) external pure override {
        revert("Use a revert branch and merge");
    }

    struct MergeProposal {
        string source;
        string target;
        string cid;
        bytes32 sourceHash;
        bytes32 targetHash;
    }

    function proposeMerge(MergeProposal calldata proposal) external
        ProjectExist(proposal.source) ProjectExist(proposal.target)
    {
        uint256 targetID = NameToID[proposal.target];
        uint256 sourceID = NameToID[proposal.source];
        require(sourceID != targetID, "Choose a different target branch");
        require(token.balanceOf(msg.sender, sourceID) > 0 || token.balanceOf(msg.sender, targetID) > 0,
            "Only branch token holders can propose");

        string[] memory sourceHistory = publicProjects[sourceID].changes.getChangesOrChangeProposals(true);
        Project storage project = publicProjects[targetID];
        require(keccak256(abi.encode(sourceHistory)) == proposal.sourceHash, "Source history changed");
        require(_historyHash(project) == proposal.targetHash, "Target history changed");
        require(sourceHistory.length > 0, "Source branch has no commits");

        project.changes.createChangeProposal(proposal.cid);
        ReviewRequest storage request = reviews[targetID][proposal.cid];
        request.source = proposal.source;
        request.sourceHead = sourceHistory[sourceHistory.length - 1];
        request.sourceHash = proposal.sourceHash;
        request.targetHash = proposal.targetHash;
        request.sourceLength = sourceHistory.length;
        request.sourceEpoch = epochs[sourceID];
        request.proposer = msg.sender;
        emit MergeProposed(proposal.target, proposal.source, proposal.cid, msg.sender);
    }

    function _requireProposer(string calldata branch) internal view virtual;

    function proposeRebase(string calldata target, string calldata source, string calldata cid,
        string[] calldata rewritten, bytes32 expectedTarget, bytes32 expectedSource)
        external ProjectExist(target) ProjectExist(source)
    {
        uint targetID = NameToID[target];
        Project storage upstream = publicProjects[NameToID[source]];
        _requireProposer(target);
        require(_historyHash(upstream) == expectedSource, "Source history changed");
        _recordProposal(target, cid, expectedTarget);
        ReviewRequest storage request = reviews[targetID][cid];
        request.source = source;
        request.sourceHash = expectedSource;
        publicProjects[targetID].changes.planRebase(upstream.changes, rebases[targetID][cid], rewritten);
        emit RebaseProposed(target, source, cid);
    }

    function getRebase(string calldata target, string calldata cid) external view
        returns (string[] memory original, string[] memory replacement)
    {
        ChangesLibrary.RebasePlan storage plan = rebases[NameToID[target]][cid];
        return (plan.original, plan.replacement);
    }

    function _proposeCommit(string calldata branch, string calldata cid, bytes32 expectedHistory) internal {
        _recordProposal(branch, cid, expectedHistory);
        emit CommitProposed(branch, cid, msg.sender);
    }

    function _recordProposal(string calldata branch, string calldata cid, bytes32 expectedHistory) internal {
        uint256 id = NameToID[branch];
        Project storage project = publicProjects[id];
        require(_historyHash(project) == expectedHistory, "Branch history changed");
        project.changes.createChangeProposal(cid);
        ReviewRequest storage request = reviews[id][cid];
        request.targetHash = expectedHistory;
        request.proposer = msg.sender;
    }

    function voteForReview(string calldata target, string calldata cid, bool approved) external ProjectExist(target) {
        uint256 targetID = NameToID[target];
        ReviewRequest storage request = reviews[targetID][cid];
        _requireActive(request, publicProjects[targetID]);
        require(token.balanceOf(msg.sender, targetID) > 0, "Only target token holders can review");
        if (approved) request.reviewers.add(msg.sender);
        else request.reviewers.remove(msg.sender);
        emit ReviewVote(target, cid, msg.sender, approved);
        if (approved) {
            (uint256 approvals, uint256 required) = _approval(request, targetID);
            if (approvals >= required) _acceptReview(target, cid, targetID, request, msg.sender);
        }
    }

    function acceptReview(string calldata target, string calldata cid) external ProjectExist(target) {
        uint256 targetID = NameToID[target];
        ReviewRequest storage request = reviews[targetID][cid];
        _requireActive(request, publicProjects[targetID]);
        require(msg.sender != request.proposer && request.reviewers.contains(msg.sender) &&
            token.balanceOf(msg.sender, targetID) > 0, "An approving target reviewer must accept");
        (uint256 approvals, uint256 required) = _approval(request, targetID);
        require(approvals >= required, "More target approvals required");
        _acceptReview(target, cid, targetID, request, msg.sender);
    }

    function _acceptReview(
        string calldata target,
        string calldata cid,
        uint256 targetID,
        ReviewRequest storage request,
        address reviewer
    ) private {
        request.merged = true;
        ChangesLibrary.RebasePlan storage plan = rebases[targetID][cid];
        if (plan.common != 0) {
            publicProjects[targetID].changes.applyRebase(publicProjects[NameToID[request.source]].changes, plan, cid);
            ++epochs[targetID];
            emit RebaseAccepted(target, request.source, cid);
        } else if (bytes(request.source).length == 0) {
            publicProjects[targetID].changes.acceptChangeProposal(cid);
            emit CommitAccepted(target, cid, reviewer);
        } else {
            publicProjects[targetID].changes.acceptMergeProposal(cid, request.sourceHead);
            checkpointEpochs[targetID][request.source] = request.sourceEpoch;
            checkpoints[targetID][request.source] = Checkpoint(request.sourceHash, request.sourceLength, cid);
            emit MergeAccepted(target, request.source, cid, reviewer);
        }
    }

    function getReview(string calldata target, string calldata cid, address reviewer) external view
        ProjectExist(target) returns (ReviewStatus memory status)
    {
        uint256 targetID = NameToID[target];
        ReviewRequest storage request = reviews[targetID][cid];
        status.rebase = rebases[targetID][cid].common != 0;
        status.source = request.source;
        status.proposer = request.proposer;
        (status.approvals, status.required) = _approval(request, targetID);
        status.voted = request.reviewers.contains(reviewer);
        status.merged = request.merged;
        status.stale = !request.merged && _historyHash(publicProjects[targetID]) != request.targetHash;
    }

    function getMergeCheckpoint(string calldata target, string calldata source) external view
        ProjectExist(target) returns (Checkpoint memory)
    {
        uint id = NameToID[target];
        Checkpoint storage checkpoint = checkpoints[id][source];
        if (checkpointEpochs[id][source] != epochs[NameToID[source]]) return Checkpoint(0, 0, "");
        if (epochs[id] == 0 || checkpoint.sourceLength == 0) return checkpoint;
        string[] memory history = publicProjects[id].changes.getChangesOrChangeProposals(true);
        for (uint i; i < history.length; ++i) {
            if (keccak256(bytes(history[i])) == keccak256(bytes(checkpoint.mergeCID))) return checkpoint;
        }
        return Checkpoint(0, 0, "");
    }

    function _approval(ReviewRequest storage request, uint256 targetID) private view returns (uint256 approvals, uint256 required) {
        required = token.totalSupply(targetID) / 2 + 1;
        for (uint256 i; i < request.reviewers.length(); i++) {
            approvals += token.balanceOf(request.reviewers.at(i), targetID);
        }
    }

    function _requireActive(ReviewRequest storage request, Project storage target) private view {
        require(request.proposer != address(0) && !request.merged, "Review is not pending");
        require(_historyHash(target) == request.targetHash, "Target changed; open a new review");
    }

    function _historyHash(Project storage project) internal view returns (bytes32) {
        return keccak256(abi.encode(project.changes.getChangesOrChangeProposals(true)));
    }
}
