Feature: Change can_watch of a granted permission depending on its can_view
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
      | group_id | item_id | can_view_generated        |
      | 23       | 100     | content_with_descendants  |
      | 23       | 101     | info                      |
      | 23       | 103     | info                      |
    And the database has the following table "permissions_granted":
      | group_id | item_id | can_view | source_group_id | latest_update_at    |
      | 23       | 100     | content  | 23              | 2019-05-30 11:00:00 |
    And the database has the following table "attempts":
      | id | participant_id |
      | 0  | 21             |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id |
      | 0          | 21             | 103     |
    And the database table "permissions_generated" also has the following rows:
      | group_id | item_id | can_view_generated | can_grant_view_generated | can_watch_generated | can_edit_generated | is_owner_generated |
      | 21       | 102     | solution           | solution_with_grant      | answer_with_grant   | all_with_grant     | true               |
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | can_grant_view      | can_watch         | can_edit | is_owner | origin           | source_group_id | latest_update_at    |
      | 21       | 102     | solution | solution_with_grant | answer_with_grant | all      | true     | group_membership | 23              | 2019-05-30 11:00:00 |

  Scenario Outline: Updating can_watch/can_view succeeds and stores the expected values
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view     | can_watch     | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | <old_view>   | <old_watch>   | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    <json>
    """
    Then the response should be "updated"
    And the table "permissions_granted" at source_group_id "25" should be:
      | can_view   | can_watch   |
      | <can_view> | <can_watch> |
  Examples:
    | old_view | old_watch         | json                                         | can_view | can_watch |
    | none     | none              | {"can_view":"info","can_watch":"result"}     | info     | result    |
    | info     | none              | {"can_watch":"result"}                       | info     | result    |
    | content  | none              | {"can_watch":"result"}                       | content  | result    |
    | content  | result            | {"can_view":"info"}                          | info     | result    |
    | content  | answer            | {"can_view":"info"}                          | info     | result    |
    | content  | answer_with_grant | {"can_view":"info"}                          | info     | result    |

  Scenario Outline: Lowering can_view to none deletes the grant
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view   | can_watch   | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | <old_view> | <old_watch> | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    <json>
    """
    Then the response should be "updated"
    And the table "permissions_granted" at source_group_id "25" should be empty
  Examples:
    | old_view | old_watch | json                                     |
    | content  | answer    | {"can_view":"none"}                      |
    | content  | result    | {"can_view":"none"}                      |
    | info     | result    | {"can_view":"none","can_watch":"result"} |

  Scenario Outline: Raising can_watch is refused when the view level of the grant is too low
    Given I am the user with id "21"
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view   | can_watch | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | <old_view> | none      | group_membership | 25              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    <json>
    """
    Then the response code should be 400
    And the response body should be, in JSON:
    """
    {
      "error_text": "Invalid input data",
      "errors": {"can_watch": ["the value is not permitted"]},
      "message": "Bad Request",
      "success": false
    }
    """
    And the table "permissions_granted" at source_group_id "25" should be:
      | can_view   | can_watch |
      | <old_view> | none      |
  Examples:
    | old_view | json                                      |
    | none     | {"can_watch":"result"}                    |
    | info     | {"can_watch":"answer"}                    |
    | info     | {"can_watch":"answer_with_grant"}         |
    | info     | {"can_view":"info","can_watch":"answer"}  |
    | content  | {"can_view":"info","can_watch":"answer"}  |

  Scenario: Another grant with a higher can_view does not make result legal
    Given I am the user with id "21"
    And the database table "permissions_generated" also has the following rows:
      | group_id | item_id | can_view_generated | can_grant_view_generated | can_watch_generated | can_edit_generated | is_owner_generated |
      | 23       | 102     | content            | none                     | none                | none               | false              |
    And the database table "permissions_granted" also has the following rows:
      | group_id | item_id | can_view | can_watch | origin           | source_group_id | latest_update_at    |
      | 23       | 102     | none     | none      | group_membership | 25              | 2019-05-30 11:00:00 |
      | 23       | 102     | content  | none      | group_membership | 23              | 2019-05-30 11:00:00 |
    When I send a PUT request to "/groups/25/permissions/23/102" with the following body:
    """
    {"can_watch":"result"}
    """
    Then the response code should be 400
    And the table "permissions_granted" at source_group_id "25" should be:
      | can_view | can_watch |
      | none     | none      |
