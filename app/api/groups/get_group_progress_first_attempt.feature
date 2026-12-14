Feature: Display the first-attempt progress of groups on a subset of items (groupGroupProgress with attempt_view=first)
  Background:
    Given the database has the following table "groups":
      | id | type  | name      |
      | 1  | Base  | Root      |
      | 11 | Class | Our Class |
    And the database has the following users:
      | group_id | login |
      | 21       | owner |
      | 51       | alice |
      | 53       | bob   |
    And the database has the following table "group_managers":
      | group_id | manager_id | can_watch_members |
      | 1        | 21         | true              |
    And the database has the following table "groups_groups":
      | parent_group_id | child_group_id |
      | 1               | 11             |
      | 11              | 51             |
      | 11              | 53             |
    And the groups ancestors are computed
    And the database has the following table "items":
      | id  | type    | default_language_tag | allows_multiple_attempts |
      | 100 | Chapter | fr                   | true                     |
      | 110 | Task    | fr                   | false                    |
      | 120 | Task    | fr                   | false                    |
      | 130 | Task    | fr                   | true                     |
    And the database has the following table "items_items":
      | parent_item_id | child_item_id | child_order |
      | 100            | 110           | 0           |
      | 100            | 120           | 1           |
      | 100            | 130           | 2           |
    And the items ancestors are computed
    And the database has the following table "permissions_generated":
      | group_id | item_id | can_view_generated | can_watch_generated |
      | 21       | 100     | info               | result              |
      | 21       | 110     | info               | none                |
      | 21       | 120     | info               | none                |
      | 21       | 130     | info               | none                |
    And the database has the following table "attempts":
      | participant_id | id | parent_attempt_id | root_item_id |
      | 51             | 0  | null              | null         |
      | 51             | 1  | 0                 | 100          |
      | 51             | 2  | 0                 | 100          |
      | 51             | 3  | 2                 | 130          |
      | 53             | 0  | null              | null         |
      | 53             | 1  | 0                 | 130          |
      | 53             | 2  | 0                 | 130          |
      | 53             | 3  | 0                 | 100          |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | started_at          | score_computed | hints_cached | submissions | validated_at        | latest_activity_at  |
      # alice: first sitting (attempt 1) never opened 120 and 130
      | 1          | 51             | 100     | 2020-01-01 10:00:00 | 40             | 0            | 0           | null                | 2020-01-01 10:30:00 |
      | 1          | 51             | 110     | 2020-01-01 10:00:00 | 40             | 1            | 2           | null                | 2020-01-01 10:20:00 |
      | 2          | 51             | 100     | 2020-01-01 11:00:00 | 100            | 0            | 0           | 2020-01-01 11:50:00 | 2020-01-01 11:50:00 |
      | 2          | 51             | 110     | 2020-01-01 11:00:00 | 100            | 3            | 4           | 2020-01-01 11:10:00 | 2020-01-01 11:10:00 |
      | 2          | 51             | 120     | 2020-01-01 11:10:00 | 100            | 0            | 1           | 2020-01-01 11:20:00 | 2020-01-01 11:20:00 |
      | 3          | 51             | 130     | 2020-01-01 11:20:00 | 100            | 0            | 1           | 2020-01-01 11:30:00 | 2020-01-01 11:30:00 |
      # bob: first sitting is the default attempt 0, with two attempts on 130 under it
      | 0          | 53             | 100     | 2020-01-01 10:00:00 | 50             | 0            | 0           | null                | 2020-01-01 10:40:00 |
      | 0          | 53             | 110     | 2020-01-01 10:00:00 | 50             | 2            | 3           | null                | 2020-01-01 10:10:00 |
      | 1          | 53             | 130     | 2020-01-01 10:10:00 | 20             | 0            | 1           | null                | 2020-01-01 10:15:00 |
      | 2          | 53             | 130     | 2020-01-01 10:20:00 | 90             | 0            | 2           | null                | 2020-01-01 10:25:00 |
      | 3          | 53             | 100     | 2020-01-01 11:00:00 | 60             | 0            | 0           | null                | 2020-01-01 11:20:00 |
      | 3          | 53             | 120     | 2020-01-01 11:00:00 | 100            | 0            | 1           | 2020-01-01 11:20:00 | 2020-01-01 11:20:00 |
    And the DB time now is "2020-01-01 12:00:00"

  Scenario: Get the first-attempt progress of groups
    Given I am the user with id "21"
    When I send a GET request to "/groups/1/group-progress?parent_item_ids=100&attempt_view=first"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    [
      {"group_id": "11", "item_id": "100", "average_score": 45, "validation_rate": 0, "avg_hints_requested": 0, "avg_submissions": 0, "avg_time_spent": 7200},
      {"group_id": "11", "item_id": "110", "average_score": 45, "validation_rate": 0, "avg_hints_requested": 1.5, "avg_submissions": 2.5, "avg_time_spent": 7200},
      {"group_id": "11", "item_id": "120", "average_score": 0, "validation_rate": 0, "avg_hints_requested": 0, "avg_submissions": 0, "avg_time_spent": 0},
      {"group_id": "11", "item_id": "130", "average_score": 10, "validation_rate": 0, "avg_hints_requested": 0, "avg_submissions": 0.5, "avg_time_spent": 3300}
    ]
    """

  Scenario Outline: Best-across-attempts progress is unchanged for the same groups (<query>)
    Given I am the user with id "21"
    When I send a GET request to "/groups/1/group-progress?parent_item_ids=100<query>"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    [
      {"group_id": "11", "item_id": "100", "average_score": 80, "validation_rate": 0.5, "avg_hints_requested": 0, "avg_submissions": 0, "avg_time_spent": 6900},
      {"group_id": "11", "item_id": "110", "average_score": 75, "validation_rate": 0.5, "avg_hints_requested": 2.5, "avg_submissions": 3.5, "avg_time_spent": 5700},
      {"group_id": "11", "item_id": "120", "average_score": 100, "validation_rate": 1, "avg_hints_requested": 0, "avg_submissions": 1, "avg_time_spent": 900},
      {"group_id": "11", "item_id": "130", "average_score": 95, "validation_rate": 0.5, "avg_hints_requested": 0, "avg_submissions": 1.5, "avg_time_spent": 3600}
    ]
    """
  Examples:
    | query              |
    |                    |
    | &attempt_view=best |
