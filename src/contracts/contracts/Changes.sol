// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

library ChangesLibrary {
    // data structures initiate on new linked list

    string public constant headChanges = "Changes";
    string public constant headChangeProposals = "ChangeProposals";


    struct Change {
        address changeMaker;

        // pointers
        string before;
        string mergeBefore;
    }

    struct changesMap {
        mapping(string => Change) changes;
    }



    // create new linkedList
    function initialize(
        changesMap storage self,
        string memory baseChangeCID
    ) external {
        _append(self, baseChangeCID, msg.sender);
    }

    function initializeHistory(changesMap storage self, string[] memory history, address[] memory authors) external {
        require(history.length != 0 && history.length == authors.length, "Invalid history");
        for (uint i; i < history.length; i++) {
            _append(self, history[i], authors[i]);
        }
    }

    function initializeHistoryWithParents(
        changesMap storage self,
        string[] memory history,
        address[] memory authors,
        string[] memory mergeParents
    ) external {
        require(history.length != 0 && history.length == authors.length && history.length == mergeParents.length, "Invalid history");
        for (uint i; i < history.length; i++) {
            _append(self, history[i], authors[i]);
            self.changes[history[i]].mergeBefore = mergeParents[i];
        }
    }

    struct RebasePlan {
        string[] original;
        string[] replacement;
        uint common;
        uint baseLength;
    }

    function planRebase(changesMap storage self, changesMap storage upstream,
        RebasePlan storage plan, string[] calldata rewritten) external {
        string[] memory original = getChangesOrChangeProposals(self, true);
        string[] memory base = getChangesOrChangeProposals(upstream, true);
        uint common;
        while (common < original.length && common < base.length &&
            keccak256(bytes(original[common])) == keccak256(bytes(base[common]))) ++common;
        require(common > 0 && common < base.length, "Invalid rebase base");
        require(rewritten.length == original.length - common, "Invalid replay length");
        for (uint i = common; i < base.length; ++i) _requireNewCID(self, base[i]);
        plan.common = common;
        plan.baseLength = base.length;
        plan.original = original;
        plan.replacement = base;
        for (uint i; i < rewritten.length; ++i) {
            _requireNewCID(self, rewritten[i]);
            _requireNewCID(upstream, rewritten[i]);
            for (uint j; j < i; ++j) {
                require(keccak256(bytes(rewritten[i])) != keccak256(bytes(rewritten[j])), "Duplicate replay");
            }
            plan.replacement.push(rewritten[i]);
        }
    }

    // Preserve the former chain of parent links for historical queries.
    function applyRebase(changesMap storage self, changesMap storage upstream,
        RebasePlan storage plan, string calldata cid) external {
        string memory previous = _previous(self, headChangeProposals, cid);
        self.changes[previous].before = self.changes[cid].before;
        self.changes[headChanges].before = plan.original[plan.common - 1];
        for (uint i = plan.common; i < plan.replacement.length; ++i) {
            string memory next = plan.replacement[i];
            Change storage original = i < plan.baseLength
                ? upstream.changes[next]
                : self.changes[plan.original[plan.common + i - plan.baseLength]];
            _append(self, next, original.changeMaker);
            self.changes[next].mergeBefore = original.mergeBefore;
        }
    }

    function _append(changesMap storage self, string memory cid, address author) private {
        _requireNewCID(self, cid);
        string memory previous = self.changes[headChanges].before;
        self.changes[cid] = Change(author, bytes(previous).length == 0 ? headChanges : previous, "");
        self.changes[headChanges].before = cid;
    }

    function _requireNewCID(changesMap storage self, string memory cid) private view {
        bytes32 key = keccak256(bytes(cid));
        require(bytes(cid).length > 0 && bytes(cid).length <= 128 &&
            key != keccak256(bytes(headChanges)) && key != keccak256(bytes(headChangeProposals)) &&
            self.changes[cid].changeMaker == address(0), "Invalid or duplicate CID");
    }

    function _previous(changesMap storage self, string memory head, string memory cid) private view returns (string memory cursor) {
        cursor = head;
        while (true) {
            string memory next = self.changes[cursor].before;
            require(self.changes[next].changeMaker != address(0), "Change not found");
            if (keccak256(bytes(next)) == keccak256(bytes(cid))) return cursor;
            cursor = next;
        }
    }

    // create a change proposal and add it to the list
    function createChangeProposal(
        changesMap storage self,
        string memory changeCID
    ) external {
        _requireNewCID(self, changeCID);
        self.changes[changeCID] = Change(msg.sender, self.changes[headChangeProposals].before, "");
        self.changes[headChangeProposals].before = changeCID;
    }


    // the function create a new change by moving a change proposal from it's list to the changes list
    function acceptChangeProposal(
        changesMap storage self,
        string memory changeCID
    ) external {
        string memory changeCIDpointer = _previous(self, headChangeProposals, changeCID);

        self.changes[changeCIDpointer].before = self.changes[changeCID].before;
        self.changes[changeCID].before = self.changes[headChanges].before;
        self.changes[headChanges].before = changeCID;
    }

    function acceptMergeProposal(changesMap storage self, string memory changeCID, string memory mergeParent) external {
        require(bytes(mergeParent).length > 0 && keccak256(bytes(mergeParent)) != keccak256(bytes(changeCID)), "Invalid merge parent");
        string memory changeCIDpointer = _previous(self, headChangeProposals, changeCID);
        self.changes[changeCIDpointer].before = self.changes[changeCID].before;
        self.changes[changeCID].before = self.changes[headChanges].before;
        self.changes[changeCID].mergeBefore = mergeParent;
        self.changes[headChanges].before = changeCID;
    }

    function getParents(changesMap storage self, string calldata cid) external view returns (string memory first, string memory second) {
        Change storage change = self.changes[cid];
        require(change.changeMaker != address(0), "Change not found");
        first = change.before;
        if (keccak256(bytes(first)) == keccak256(bytes(headChanges))) first = "";
        second = change.mergeBefore;
    }


    // the function returns the two lists
    function getChangesOrChangeProposals(
        changesMap storage self,
        bool ChangesOrChangeProposals
    ) public view returns (string[] memory) {
        uint proposalCount = getChangesOrChangeProposalsCount(self, ChangesOrChangeProposals);
        string[] memory returnedList = new string[](proposalCount);

        string memory current = ChangesOrChangeProposals ? self.changes[headChanges].before : self.changes[headChangeProposals].before;

        for (uint i = 0; i < proposalCount; i++) {
            returnedList[proposalCount - i - 1] = current;
            current = self.changes[current].before;
        }

        return returnedList;
    }



    // the function returns the number of changes/change proposals in a project
    function getChangesOrChangeProposalsCount(
        changesMap storage self,
        bool ChangesOrChangeProposals
    ) public view returns (uint) {
        uint count = 0;

        string memory currentProposal = ChangesOrChangeProposals ? headChanges : headChangeProposals;

        while (self.changes[self.changes[currentProposal].before].changeMaker != address(0)) {
            count++;
            currentProposal = self.changes[currentProposal].before;
        }
        return count;
    }


    function getChangeMaker(
        changesMap storage self,
        string calldata patch
    ) external view returns (address) {
        return self.changes[patch].changeMaker;
    }


    // the function make a go back
    function removeChange(
        changesMap storage self,
        string memory changeCID) external
    {
        string memory changeCIDpointer = _previous(self, headChanges, changeCID);

        if (keccak256(abi.encodePacked(self.changes[changeCID].before)) != keccak256(abi.encodePacked(headChanges))) {
            self.changes[changeCIDpointer].before = self.changes[changeCID].before;
        } else {
            self.changes[changeCIDpointer].before = headChanges;
        }
        self.changes[changeCID].before = self.changes[headChangeProposals].before;
        self.changes[headChangeProposals].before = changeCID;
    }
}
