// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import "@openzeppelin/contracts/token/ERC1155/ERC1155.sol";
import "@openzeppelin/contracts/access/Ownable.sol";
import "@openzeppelin/contracts/token/ERC1155/extensions/ERC1155Supply.sol";

contract ProjectsToken is ERC1155Supply, Ownable {
    address public projectContract;

    constructor() ERC1155("") Ownable(msg.sender) {}

    function setProjectContract(address project) external onlyOwner {
        require(projectContract == address(0) && project.code.length > 0, "Invalid project contract");
        projectContract = project;
    }

    function mint(address account, uint256 id, uint256 amount, bytes memory data) public {
        require(msg.sender == projectContract, "Only the project contract can mint");
        _mint(account, id, amount, data);
    }
}
