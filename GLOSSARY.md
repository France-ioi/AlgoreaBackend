# Algorea Backend

API and persistence for the Algorea platform: users, groups, items, attempts, and permissions.

## Language

**User**:
A person on the platform, represented by a `User`-type group and a row in `users`.
_Avoid_: account, member (unless meaning group membership), contestant

**Profile**:
The login-module `profile` JSON stored on the user (`users.profile`). It is not the flat personal columns on `users`.
_Avoid_: user info, personal info, account details

**Login**:
The name of a user on the login-module.
_Avoid_: username, account

**Login id**:
The login-module's identifier for a user. It is not the user's group id on this platform.
_Avoid_: user id

**Personal info**:
The user's identifying attributes (notably real name) whose visibility to others is governed by personal-info access approvals.
_Avoid_: profile, private data

## Permissions

**Source group**:
The group an item permission is given as. It is the group the permission is given to, or an ancestor of that group.
_Avoid_: giver group, granting group

**Grant group access**:
A manager's right to give item permissions to the members of a group. Held on a group, it is also held on that group's descendants.
_Avoid_: manage a permission, edit a grant

**Can request help to**:
The group a grantee may open a forum thread toward for an item. Absent (NULL) means no such right.
_Avoid_: helper group id, request-help target

**Empty grant**:
A granted permission that gives nothing: no view, grant-view, watch, or edit level, not owner, cannot make sessions official, no help group, and never allowed to enter. Empty grants are not kept.
_Avoid_: none permission, zero grant, revoked row
