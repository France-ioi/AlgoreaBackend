Feature: Display the first-attempt progress of teams on a subset of items (groupTeamProgress with attempt_view=first)
  Background:
    Given the database has the following table "groups":
      | id | type  | name      |
      | 1  | Base  | Root      |
      | 11 | Class | Our Class |
      | 60 | Team  | Alpha     |
      | 62 | Team  | Beta      |
    And the database has the following users:
      | group_id | login |
      | 21       | owner |
      | 55       | carol |
    And the database has the following table "group_managers":
      | group_id | manager_id | can_watch_members |
      | 1        | 21         | true              |
    And the database has the following table "groups_groups":
      | parent_group_id | child_group_id | is_team_membership |
      | 1               | 11             | false              |
      | 11              | 60             | false              |
      | 11              | 62             | false              |
      | 60              | 55             | true               |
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
      | 60             | 0  | null              | null         |
      | 60             | 1  | 0                 | 100          |
      | 60             | 2  | 0                 | 100          |
      | 60             | 3  | 1                 | 130          |
      | 60             | 4  | 1                 | 130          |
      | 60             | 5  | 2                 | 130          |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | started_at          | score_computed | hints_cached | submissions | validated_at        | latest_activity_at  |
      # first sitting on the contest: 120 never opened, two attempts on 130
      | 1          | 60             | 100     | 2020-01-01 10:00:00 | 30             | 0            | 0           | null                | 2020-01-01 10:30:00 |
      | 1          | 60             | 110     | 2020-01-01 10:00:00 | 30             | 1            | 1           | null                | 2020-01-01 10:30:00 |
      | 3          | 60             | 130     | 2020-01-01 10:10:00 | 20             | 0            | 1           | null                | 2020-01-01 10:15:00 |
      | 4          | 60             | 130     | 2020-01-01 10:20:00 | 90             | 0            | 2           | null                | 2020-01-01 10:25:00 |
      # second sitting
      | 2          | 60             | 100     | 2020-01-01 11:00:00 | 80             | 0            | 0           | null                | 2020-01-01 11:30:00 |
      | 2          | 60             | 110     | 2020-01-01 11:00:00 | 80             | 0            | 2           | 2020-01-01 11:20:00 | 2020-01-01 11:30:00 |
      | 2          | 60             | 120     | 2020-01-01 11:00:00 | 100            | 0            | 1           | 2020-01-01 11:10:00 | 2020-01-01 11:10:00 |
      | 5          | 60             | 130     | 2020-01-01 11:10:00 | 100            | 0            | 3           | 2020-01-01 11:20:00 | 2020-01-01 11:20:00 |
    And the DB time now is "2020-01-01 12:00:00"

  Scenario: Get the first-attempt progress of teams
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/team-progress?parent_item_ids=100&attempt_view=first"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    [
      {"group_id": "60", "item_id": "100", "attempt_id": "1", "score": 30, "validated": false, "latest_activity_at": "2020-01-01T10:30:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 7200},
      {"group_id": "60", "item_id": "110", "attempt_id": "1", "score": 30, "validated": false, "latest_activity_at": "2020-01-01T10:30:00Z", "hints_requested": 1, "submissions": 1, "time_spent": 7200},
      {"group_id": "60", "item_id": "120", "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "60", "item_id": "130", "attempt_id": "3", "score": 20, "validated": false, "latest_activity_at": "2020-01-01T10:15:00Z", "hints_requested": 0, "submissions": 1, "time_spent": 6600},

      {"group_id": "62", "item_id": "100", "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "62", "item_id": "110", "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "62", "item_id": "120", "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "62", "item_id": "130", "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0}
    ]
    """

  Scenario Outline: Best-across-attempts progress is unchanged for the same teams (<query>)
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/team-progress?parent_item_ids=100<query>"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    [
      {"group_id": "60", "item_id": "100", "score": 80, "validated": false, "latest_activity_at": "2020-01-01T11:30:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 7200},
      {"group_id": "60", "item_id": "110", "score": 80, "validated": true, "latest_activity_at": "2020-01-01T11:30:00Z", "hints_requested": 0, "submissions": 2, "time_spent": 4800},
      {"group_id": "60", "item_id": "120", "score": 100, "validated": true, "latest_activity_at": "2020-01-01T11:10:00Z", "hints_requested": 0, "submissions": 1, "time_spent": 600},
      {"group_id": "60", "item_id": "130", "score": 100, "validated": true, "latest_activity_at": "2020-01-01T11:20:00Z", "hints_requested": 0, "submissions": 3, "time_spent": 4200},

      {"group_id": "62", "item_id": "100", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "62", "item_id": "110", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "62", "item_id": "120", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "62", "item_id": "130", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0}
    ]
    """
  Examples:
    | query              |
    |                    |
    | &attempt_view=best |
