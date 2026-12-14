Feature: Export the first-attempt progress of users, teams and groups as CSV (groupUserProgressCSV, groupTeamProgressCSV, groupGroupProgressCSV with attempt_view=first)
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
    And the database has the following table "items_strings":
      | item_id | language_tag | title    |
      | 100     | fr           | Contest  |
      | 110     | fr           | Task 110 |
      | 120     | fr           | Task 120 |
      | 130     | fr           | Task 130 |
      | 200     | fr           | Chapter  |
      | 210     | fr           | Task 210 |

  Scenario: Export the first-attempt progress of users
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/user-progress-csv?parent_item_ids=100,200&attempt_view=first"
    Then the response code should be 200
    And the response header "Content-Type" should be "text/csv"
    And the response header "Content-Disposition" should be "attachment; filename=users_progress_for_group_11_and_child_items_of_100_200_first_attempt.csv"
    And the response body should be:
    """
    Login;First name;Last name;Contest;1. Task 110;2. Task 120;3. Task 130;Chapter;1. Task 210
    alice;;;40;40;;;;
    bob;;;50;50;;20;;
    carol;;;30;30;;;;
    dave;;;;;;;;

    """

  Scenario Outline: Export the best-across-attempts progress of users (<query>)
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/user-progress-csv?parent_item_ids=100,200<query>"
    Then the response code should be 200
    And the response header "Content-Disposition" should be "attachment; filename=users_progress_for_group_11_and_child_items_of_100_200.csv"
    And the response body should be:
    """
    Login;First name;Last name;Contest;1. Task 110;2. Task 120;3. Task 130;Chapter;1. Task 210
    alice;;;100;100;100;100;70;70
    bob;;;60;50;100;90;;
    carol;;;80;80;;;;
    dave;;;;;;;;

    """
  Examples:
    | query              |
    |                    |
    | &attempt_view=best |

  Scenario: Export the first-attempt progress of teams
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/team-progress-csv?parent_item_ids=100,200&attempt_view=first"
    Then the response code should be 200
    And the response header "Content-Type" should be "text/csv"
    And the response header "Content-Disposition" should be "attachment; filename=teams_progress_for_group_11_and_child_items_of_100_200_first_attempt.csv"
    And the response body should be:
    """
    Team name;Contest;1. Task 110;2. Task 120;3. Task 130;Chapter;1. Task 210
    Our Team;30;30;;;;

    """

  Scenario Outline: Export the best-across-attempts progress of teams (<query>)
    Given I am the user with id "21"
    When I send a GET request to "/groups/11/team-progress-csv?parent_item_ids=100,200<query>"
    Then the response code should be 200
    And the response header "Content-Disposition" should be "attachment; filename=teams_progress_for_group_11_and_child_items_of_100_200.csv"
    And the response body should be:
    """
    Team name;Contest;1. Task 110;2. Task 120;3. Task 130;Chapter;1. Task 210
    Our Team;80;80;;;;

    """
  Examples:
    | query              |
    |                    |
    | &attempt_view=best |

  Scenario: Export the first-attempt progress of groups
    Given I am the user with id "21"
    When I send a GET request to "/groups/1/group-progress-csv?parent_item_ids=100,200&attempt_view=first"
    Then the response code should be 200
    And the response header "Content-Type" should be "text/csv"
    And the response header "Content-Disposition" should be "attachment; filename=groups_progress_for_group_1_and_child_items_of_100_200_first_attempt.csv"
    And the response body should be:
    """
    Group name;Contest;1. Task 110;2. Task 120;3. Task 130;Chapter;1. Task 210
    Our Class;30;30;;5;;

    """

  Scenario Outline: Export the best-across-attempts progress of groups (<query>)
    Given I am the user with id "21"
    When I send a GET request to "/groups/1/group-progress-csv?parent_item_ids=100,200<query>"
    Then the response code should be 200
    And the response header "Content-Disposition" should be "attachment; filename=groups_progress_for_group_1_and_child_items_of_100_200.csv"
    And the response body should be:
    """
    Group name;Contest;1. Task 110;2. Task 120;3. Task 130;Chapter;1. Task 210
    Our Class;60;57.5;50;47.5;17.5;17.5

    """
  Examples:
    | query              |
    |                    |
    | &attempt_view=best |
