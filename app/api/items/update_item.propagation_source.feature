Feature: Update item - propagation source
  Background:
    Given the application config is:
      """
      propagation:
        async: true
      """
    And the database has the following table "groups":
      | id | name | type |
      | 10 | Club | Club |
    And the database has the following user:
      | group_id | login |
      | 11       | jdoe  |
    And the database has the following table "items":
      | id | type    | default_language_tag |
      | 70 | Skill   | en                   |
      | 112 | Chapter | fr                  |
    And the database has the following table "permissions_generated":
      | group_id | item_id | can_view_generated | can_edit_generated | is_owner_generated |
      | 11       | 70      | solution           | all_with_grant     | true               |
      | 11       | 112     | solution           | all                | false              |
    And the database has the following table "permissions_granted":
      | group_id | item_id | can_view | can_edit | is_owner | source_group_id | latest_update_at    |
      | 11       | 70      | none     | all      | true     | 11              | 2019-05-30 11:00:00 |
      | 11       | 112     | solution | all      | false    | 11              | 2019-05-30 11:00:00 |
    And the database has the following table "attempts":
      | id | participant_id |
      | 0  | 11             |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed |
      | 0          | 11             | 112     | 50             |

  Scenario: Adding a child records the request id as the source of trigger-queued results
    Given I am the user with id "11"
    When I send a PUT request to "/items/70" with the following body:
      """
      {
        "children": [
          {"item_id": "112", "order": 0, "category": "Discovery", "score_weight": 1}
        ]
      }
      """
    Then the response should be "updated"
    And an event "propagation_requested" should have been dispatched
    And the queued propagation source should match the dispatched request id
