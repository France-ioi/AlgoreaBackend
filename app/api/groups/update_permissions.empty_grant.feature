Feature: Delete a group_membership grant that gives nothing
  Background:
    Given the database has the following table "groups":
      | id | name       | type  |
      | 25 | some class | Class |
    And the database has the following users:
      | group_id | login |
      | 21       | owner |
      | 23       | user  |
      | 31       | jane  |
    And the database has the following table "group_managers":
      | group_id | manager_id | can_grant_group_access |
      | 25       | 21         | 1                      |
      | 31       | 21         | 0                      |
    And the database has the following table "groups_groups":
      | parent_group_id | child_group_id |
      | 25              | 23             |
      | 25              | 31             |
    And the groups ancestors are computed
    And the database has the following table "items":
      | id  | default_language_tag |
      | 100 | fr                   |
      | 101 | fr                   |
      | 102 | fr                   |
      | 103 | fr                   |
    And the database has the following table "items_items":
      | parent_item_id | child_item_id | content_view_propagation | grant_view_propagation | watch_propagation | edit_propagation | child_order |
      | 100            | 101           | as_info                  | false                  | false             | false            | 0           |
      | 101            | 102           | as_content               | false                  | false             | false            | 0           |
      | 102            | 103           | as_content               | true                   | true              | true             | 0           |
    And the database has the following table "items_ancestors":
      | ancestor_item_id | child_item_id |
      | 100              | 101           |
      | 100              | 102           |
      | 100              | 103           |
      | 101              | 102           |
      | 101              | 103           |
      | 102              | 103           |
    And the database has the following table "permissions_generated":
      | group_id | item_id | can_view_generated       |
      | 23       | 100     | content_with_descendants |
      | 23       | 101     | info                     |
      | 23       | 103     | info                     |
    And the database has the following table "permissions_granted":
      | group_id | item_id | can_view | source_group_id | latest_update_at    |
      | 23       | 100     | content  | 23              | 2019-05-30 11:00:00 |
    And the database has the following table "attempts":
      | id | participant_id |
      | 0  | 21             |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id |
      | 0          | 21             | 103     |

  Scenario: Lowering every permission to the minimum deletes the grant
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | can_grant_view | can_watch | can_edit | is_owner | can_make_session_official | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | content  | enter          | result    | children | true     | true                      | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_view":"none","can_grant_view":"none","can_watch":"none","can_edit":"none","is_owner":false,"can_make_session_official":false}
    """
    Then the response should be "updated"
    And the table "permissions_granted" should be:
      | group_id | item_id | source_group_id | origin           | can_view |
      | 23       | 100     | 23              | group_membership | content  |
    And the table "permissions_generated" should be:
      | group_id | item_id | can_view_generated | can_grant_view_generated | can_watch_generated | can_edit_generated | is_owner_generated |
      | 23       | 100     | content            | none                     | none                | none               | false              |
      | 23       | 101     | info               | none                     | none                | none               | false              |
      | 23       | 102     | none               | none                     | none                | none               | false              |
      | 23       | 103     | none               | none                     | none                | none               | false              |
    And the table "permissions_propagate" should be empty
    And the table "attempts" should remain unchanged
    And the table "results" should remain unchanged

  Scenario: Re-sending the minimum for an already-empty grant deletes it
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | can_grant_view | can_watch | can_edit | is_owner | can_make_session_official | can_enter_from      | can_enter_until     | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | none     | none           | none      | none     | false    | false                     | 9999-12-31 23:59:59 | 9999-12-31 23:59:59 | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_view":"none","can_grant_view":"none","can_watch":"none","can_edit":"none","is_owner":false,"can_make_session_official":false,"can_enter_from":"9999-12-31T23:59:59Z","can_enter_until":"9999-12-31T23:59:59Z"}
    """
    Then the response should be "updated"
    And the table "permissions_granted" should be:
      | group_id | item_id | source_group_id | origin           | can_view |
      | 23       | 100     | 23              | group_membership | content  |
    And the table "permissions_generated" should be:
      | group_id | item_id | can_view_generated | can_grant_view_generated | can_watch_generated | can_edit_generated | is_owner_generated |
      | 23       | 100     | content            | none                     | none                | none               | false              |
      | 23       | 101     | info               | none                     | none                | none               | false              |
      | 23       | 102     | none               | none                     | none                | none               | false              |
      | 23       | 103     | none               | none                     | none                | none               | false              |
    And the table "permissions_propagate" should be empty

  Scenario: A never-enter grant with only can_enter_until set is deleted
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | can_enter_from      | can_enter_until     | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | none     | 9999-12-31 23:59:59 | 2019-05-30 11:00:00 | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_enter_until":"2019-05-30T11:00:00Z"}
    """
    Then the response should be "updated"
    And the table "permissions_granted" should be:
      | group_id | item_id | source_group_id | origin           | can_view |
      | 23       | 100     | 23              | group_membership | content  |
    And the table "permissions_generated" should be:
      | group_id | item_id | can_view_generated |
      | 23       | 100     | content            |
      | 23       | 101     | info               |
      | 23       | 102     | none               |
      | 23       | 103     | none               |

  Scenario: Setting only can_enter_until on a new grant does not keep it
    Given I am the user with id "21"
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_enter_until":"2019-05-30T11:00:00Z"}
    """
    Then the response should be "updated"
    And the table "permissions_granted" should remain unchanged
    And the table "permissions_generated" should be:
      | group_id | item_id | can_view_generated |
      | 23       | 100     | content            |
      | 23       | 101     | info               |
      | 23       | 102     | none               |
      | 23       | 103     | none               |
    And the table "permissions_propagate" should be empty

  Scenario: A grant kept alive only by a help group is not deleted
    Given I am the user with id "21"
    And the database table "permissions_generated" also has the following rows:
      | group_id | item_id | can_view_generated | can_grant_view_generated |
      | 21       | 102     | content            | content                  |
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | can_request_help_to | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | content  | 25                  | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_view":"none"}
    """
    Then the response should be "updated"
    And the table "permissions_granted" at source_group_id "25" should be:
      | group_id | item_id | can_view | can_request_help_to | origin           |
      | 23       | 102     | none     | 25                  | group_membership |

  Scenario: A grant kept alive only by an open entry window is not deleted
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | can_enter_from      | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | content  | 2019-05-30 11:00:00 | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_view":"none"}
    """
    Then the response should be "updated"
    And the table "permissions_granted" at source_group_id "25" should be:
      | group_id | item_id | can_view | can_enter_from      | origin           |
      | 23       | 102     | none     | 2019-05-30 11:00:00 | group_membership |

  Scenario: Grants of other origins and other source groups stay
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | content  | group_membership | 25              | 2019-05-30 11:00:00 |
      | 23       | 102     | content  | group_membership | 23              | 2019-05-30 11:00:00 |
      | 23       | 102     | info     | item_unlocking   | 25              | 2019-05-30 11:00:00 |
      | 23       | 102     | info     | self             | 25              | 2019-05-30 11:00:00 |
      | 23       | 102     | info     | other            | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_view":"none"}
    """
    Then the response should be "updated"
    And the table "permissions_granted" should be:
      | group_id | item_id | source_group_id | origin           | can_view |
      | 23       | 100     | 23              | group_membership | content  |
      | 23       | 102     | 23              | group_membership | content  |
      | 23       | 102     | 25              | item_unlocking   | info     |
      | 23       | 102     | 25              | self             | info     |
      | 23       | 102     | 25              | other            | info     |
    And the table "permissions_generated" should be:
      | group_id | item_id | can_view_generated |
      | 23       | 100     | content            |
      | 23       | 101     | info               |
      | 23       | 102     | content            |
      | 23       | 103     | content            |

  Scenario: A request that leaves the grant non-empty updates it
    Given I am the user with id "21"
    And the database table "permissions_generated" also has the following rows:
      | group_id | item_id | can_view_generated | can_grant_view_generated |
      | 21       | 102     | info               | enter                    |
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | none     | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_view":"info"}
    """
    Then the response should be "updated"
    And the table "permissions_granted" at source_group_id "25" should be:
      | group_id | item_id | can_view | origin           |
      | 23       | 102     | info     | group_membership |
