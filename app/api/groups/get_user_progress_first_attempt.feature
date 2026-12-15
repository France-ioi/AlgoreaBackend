Feature: Display the first-attempt progress of users on a subset of items (groupUserProgress with attempt_view=first)
  Background:
    Given the database has the following table "groups":
      | id | type  | name      |
      | 1  | Base  | Root      |
      | 11 | Class | Our Class |
      | 60 | Team  | Our Team  |
    And the database has the following users:
      | group_id | login |
      | 21       | owner |
      | 51       | alice |
      | 53       | bob   |
      | 55       | carol |
      | 57       | dave  |
    And the database has the following table "group_managers":
      | group_id | manager_id | can_watch_members |
      | 1        | 21         | true              |
    And the database has the following table "groups_groups":
      | parent_group_id | child_group_id | is_team_membership |
      | 1               | 11             | false              |
      | 11              | 51             | false              |
      | 11              | 53             | false              |
      | 11              | 57             | false              |
      | 11              | 60             | false              |
      | 60              | 55             | true               |
    And the groups ancestors are computed
    And the database has the following table "items":
      | id  | type    | default_language_tag | allows_multiple_attempts |
      | 100 | Chapter | fr                   | true                     |
      | 110 | Task    | fr                   | false                    |
      | 120 | Task    | fr                   | false                    |
      | 130 | Task    | fr                   | true                     |
      | 200 | Chapter | fr                   | false                    |
      | 210 | Task    | fr                   | false                    |
      | 300 | Chapter | fr                   | true                     |
    And the database has the following table "items_items":
      | parent_item_id | child_item_id | child_order |
      | 100            | 110           | 0           |
      | 100            | 120           | 1           |
      | 100            | 130           | 2           |
      | 200            | 210           | 0           |
      | 300            | 200           | 0           |
    And the items ancestors are computed
    And the database has the following table "permissions_generated":
      | group_id | item_id | can_view_generated | can_watch_generated |
      | 21       | 100     | info               | result              |
      | 21       | 110     | info               | none                |
      | 21       | 120     | info               | none                |
      | 21       | 130     | info               | none                |
      | 21       | 200     | info               | result              |
      | 21       | 210     | info               | none                |
    And the database has the following table "attempts":
      | participant_id | id | parent_attempt_id | root_item_id |
      | 51             | 0  | null              | null         |
      | 51             | 1  | 0                 | 100          |
      | 51             | 2  | 0                 | 100          |
      | 51             | 3  | 2                 | 130          |
      | 51             | 4  | 0                 | 300          |
      | 51             | 5  | 0                 | 300          |
      | 53             | 0  | null              | null         |
      | 53             | 1  | 0                 | 130          |
      | 53             | 2  | 0                 | 130          |
      | 53             | 3  | 0                 | 100          |
      | 60             | 0  | null              | null         |
      | 60             | 1  | 0                 | 100          |
      | 60             | 2  | 0                 | 100          |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | started_at          | score_computed | hints_cached | submissions | validated_at        | latest_activity_at  |
      # alice: first sitting on the contest (attempt 1) never opened 120 and 130
      | 1          | 51             | 100     | 2020-01-01 10:00:00 | 40             | 0            | 0           | null                | 2020-01-01 10:30:00 |
      | 1          | 51             | 110     | 2020-01-01 10:00:00 | 40             | 1            | 2           | null                | 2020-01-01 10:20:00 |
      # alice: second sitting (attempt 2) improves everything
      | 2          | 51             | 100     | 2020-01-01 11:00:00 | 100            | 0            | 0           | 2020-01-01 11:50:00 | 2020-01-01 11:50:00 |
      | 2          | 51             | 110     | 2020-01-01 11:00:00 | 100            | 3            | 4           | 2020-01-01 11:10:00 | 2020-01-01 11:10:00 |
      | 2          | 51             | 120     | 2020-01-01 11:10:00 | 100            | 0            | 1           | 2020-01-01 11:20:00 | 2020-01-01 11:20:00 |
      # alice: 130 allows multiple attempts, its only attempt is under the second sitting
      | 3          | 51             | 130     | 2020-01-01 11:20:00 | 100            | 0            | 1           | 2020-01-01 11:30:00 | 2020-01-01 11:30:00 |
      # alice: 300 is the nearest multi-attempt ancestor of 200, 200 was only opened in the second attempt on 300
      | 4          | 51             | 300     | 2020-01-01 11:30:00 | 0              | 0            | 0           | null                | 2020-01-01 11:30:00 |
      | 5          | 51             | 300     | 2020-01-01 11:40:00 | 70             | 0            | 0           | null                | 2020-01-01 11:45:00 |
      | 5          | 51             | 200     | 2020-01-01 11:40:00 | 70             | 0            | 0           | null                | 2020-01-01 11:45:00 |
      | 5          | 51             | 210     | 2020-01-01 11:40:00 | 70             | 0            | 1           | null                | 2020-01-01 11:45:00 |
      # bob: first sitting is the default attempt 0, with two attempts on 130 under it
      | 0          | 53             | 100     | 2020-01-01 10:00:00 | 50             | 0            | 0           | null                | 2020-01-01 10:40:00 |
      | 0          | 53             | 110     | 2020-01-01 10:00:00 | 50             | 2            | 3           | null                | 2020-01-01 10:10:00 |
      | 1          | 53             | 130     | 2020-01-01 10:10:00 | 20             | 0            | 1           | null                | 2020-01-01 10:15:00 |
      | 2          | 53             | 130     | 2020-01-01 10:20:00 | 90             | 0            | 2           | null                | 2020-01-01 10:25:00 |
      # bob: 120 has only been done in a later attempt on the contest
      | 3          | 53             | 100     | 2020-01-01 11:00:00 | 60             | 0            | 0           | null                | 2020-01-01 11:20:00 |
      | 3          | 53             | 120     | 2020-01-01 11:00:00 | 100            | 0            | 1           | 2020-01-01 11:20:00 | 2020-01-01 11:20:00 |
      # carol's team: two sittings
      | 1          | 60             | 100     | 2020-01-01 10:00:00 | 30             | 0            | 0           | null                | 2020-01-01 10:30:00 |
      | 1          | 60             | 110     | 2020-01-01 10:00:00 | 30             | 0            | 1           | null                | 2020-01-01 10:30:00 |
      | 2          | 60             | 100     | 2020-01-01 11:00:00 | 80             | 0            | 0           | null                | 2020-01-01 11:30:00 |
      | 2          | 60             | 110     | 2020-01-01 11:00:00 | 80             | 0            | 2           | null                | 2020-01-01 11:30:00 |
    And the DB time now is "2020-01-01 12:00:00"

  Scenario: Get the first-attempt progress of users
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/user-progress?parent_item_ids=100,200&attempt_view=first"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    [
      {"group_id": "51", "item_id": "100", "participant_id": "51", "attempt_id": "1", "score": 40, "validated": false, "latest_activity_at": "2020-01-01T10:30:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 7200},
      {"group_id": "51", "item_id": "110", "participant_id": "51", "attempt_id": "1", "score": 40, "validated": false, "latest_activity_at": "2020-01-01T10:20:00Z", "hints_requested": 1, "submissions": 2, "time_spent": 7200},
      {"group_id": "51", "item_id": "120", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "51", "item_id": "130", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "51", "item_id": "200", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "51", "item_id": "210", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},

      {"group_id": "53", "item_id": "100", "participant_id": "53", "attempt_id": "0", "score": 50, "validated": false, "latest_activity_at": "2020-01-01T10:40:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 7200},
      {"group_id": "53", "item_id": "110", "participant_id": "53", "attempt_id": "0", "score": 50, "validated": false, "latest_activity_at": "2020-01-01T10:10:00Z", "hints_requested": 2, "submissions": 3, "time_spent": 7200},
      {"group_id": "53", "item_id": "120", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "53", "item_id": "130", "participant_id": "53", "attempt_id": "1", "score": 20, "validated": false, "latest_activity_at": "2020-01-01T10:15:00Z", "hints_requested": 0, "submissions": 1, "time_spent": 6600},
      {"group_id": "53", "item_id": "200", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "53", "item_id": "210", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},

      {"group_id": "55", "item_id": "100", "participant_id": "60", "attempt_id": "1", "score": 30, "validated": false, "latest_activity_at": "2020-01-01T10:30:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 7200},
      {"group_id": "55", "item_id": "110", "participant_id": "60", "attempt_id": "1", "score": 30, "validated": false, "latest_activity_at": "2020-01-01T10:30:00Z", "hints_requested": 0, "submissions": 1, "time_spent": 7200},
      {"group_id": "55", "item_id": "120", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "55", "item_id": "130", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "55", "item_id": "200", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "55", "item_id": "210", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},

      {"group_id": "57", "item_id": "100", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "110", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "120", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "130", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "200", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "210", "participant_id": null, "attempt_id": null, "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0}
    ]
    """

  Scenario Outline: Best-across-attempts progress is unchanged for the same participants (<query>)
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/user-progress?parent_item_ids=100<query>"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    [
      {"group_id": "51", "item_id": "100", "score": 100, "validated": true, "latest_activity_at": "2020-01-01T11:50:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 6600},
      {"group_id": "51", "item_id": "110", "score": 100, "validated": true, "latest_activity_at": "2020-01-01T11:10:00Z", "hints_requested": 3, "submissions": 4, "time_spent": 4200},
      {"group_id": "51", "item_id": "120", "score": 100, "validated": true, "latest_activity_at": "2020-01-01T11:20:00Z", "hints_requested": 0, "submissions": 1, "time_spent": 600},
      {"group_id": "51", "item_id": "130", "score": 100, "validated": true, "latest_activity_at": "2020-01-01T11:30:00Z", "hints_requested": 0, "submissions": 1, "time_spent": 600},

      {"group_id": "53", "item_id": "100", "score": 60, "validated": false, "latest_activity_at": "2020-01-01T11:20:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 7200},
      {"group_id": "53", "item_id": "110", "score": 50, "validated": false, "latest_activity_at": "2020-01-01T10:10:00Z", "hints_requested": 2, "submissions": 3, "time_spent": 7200},
      {"group_id": "53", "item_id": "120", "score": 100, "validated": true, "latest_activity_at": "2020-01-01T11:20:00Z", "hints_requested": 0, "submissions": 1, "time_spent": 1200},
      {"group_id": "53", "item_id": "130", "score": 90, "validated": false, "latest_activity_at": "2020-01-01T10:25:00Z", "hints_requested": 0, "submissions": 2, "time_spent": 6600},

      {"group_id": "55", "item_id": "100", "score": 80, "validated": false, "latest_activity_at": "2020-01-01T11:30:00Z", "hints_requested": 0, "submissions": 0, "time_spent": 7200},
      {"group_id": "55", "item_id": "110", "score": 80, "validated": false, "latest_activity_at": "2020-01-01T11:30:00Z", "hints_requested": 0, "submissions": 2, "time_spent": 7200},
      {"group_id": "55", "item_id": "120", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "55", "item_id": "130", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},

      {"group_id": "57", "item_id": "100", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "110", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "120", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0},
      {"group_id": "57", "item_id": "130", "score": 0, "validated": false, "latest_activity_at": null, "hints_requested": 0, "submissions": 0, "time_spent": 0}
    ]
    """
  Examples:
    | query              |
    |                    |
    | &attempt_view=best |
