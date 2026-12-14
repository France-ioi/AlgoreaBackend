Feature: Export the first-attempt progress of a group with answers as a ZIP file (groupGroupProgressWithAnswersZIP with attempt_view=first)
  Background:
    Given the database has the following table "groups":
      | id | type  | name      |
      | 1  | Base  | Root      |
      | 11 | Class | Our Class |
    And the database has the following users:
      | group_id | login | default_language |
      | 21       | owner | fr               |
      | 51       | alice | fr               |
      | 53       | bob   | fr               |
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
      | 110 | Chapter | fr                   | false                    |
      | 111 | Task    | fr                   | false                    |
      | 130 | Task    | fr                   | true                     |
    And the database has the following table "items_strings":
      | item_id | language_tag | title       |
      | 100     | fr           | Contest     |
      | 110     | fr           | Chapter 110 |
      | 111     | fr           | Task 111    |
      | 130     | fr           | Task 130    |
    And the database has the following table "items_items":
      | parent_item_id | child_item_id | child_order |
      | 100            | 110           | 0           |
      | 100            | 130           | 1           |
      | 110            | 111           | 0           |
    And the items ancestors are computed
    And the database has the following table "permissions_generated":
      | group_id | item_id | can_view_generated | can_watch_generated |
      | 21       | 100     | info               | answer              |
      | 21       | 110     | info               | none                |
      | 21       | 111     | info               | none                |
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
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | started_at          | score_computed | hints_cached | submissions | validated_at        | latest_activity_at  |
      # alice: first sitting (attempt 1) never opened 130
      | 1          | 51             | 100     | 2020-01-01 10:00:00 | 40             | 0            | 0           | null                | 2020-01-01 10:20:00 |
      | 1          | 51             | 110     | 2020-01-01 10:00:00 | 40             | 0            | 0           | null                | 2020-01-01 10:20:00 |
      | 1          | 51             | 111     | 2020-01-01 10:00:00 | 40             | 0            | 1           | null                | 2020-01-01 10:20:00 |
      | 2          | 51             | 100     | 2020-01-01 11:00:00 | 100            | 0            | 0           | 2020-01-01 11:30:00 | 2020-01-01 11:30:00 |
      | 2          | 51             | 110     | 2020-01-01 11:00:00 | 100            | 0            | 0           | 2020-01-01 11:10:00 | 2020-01-01 11:10:00 |
      | 2          | 51             | 111     | 2020-01-01 11:00:00 | 100            | 0            | 2           | 2020-01-01 11:10:00 | 2020-01-01 11:10:00 |
      | 3          | 51             | 130     | 2020-01-01 11:20:00 | 100            | 0            | 1           | 2020-01-01 11:30:00 | 2020-01-01 11:30:00 |
      # bob: first sitting is the default attempt 0, with two attempts on 130 under it
      | 0          | 53             | 100     | 2020-01-01 10:00:00 | 50             | 0            | 0           | null                | 2020-01-01 10:10:00 |
      | 0          | 53             | 110     | 2020-01-01 10:00:00 | 50             | 0            | 0           | null                | 2020-01-01 10:10:00 |
      | 0          | 53             | 111     | 2020-01-01 10:00:00 | 50             | 0            | 1           | null                | 2020-01-01 10:10:00 |
      | 1          | 53             | 130     | 2020-01-01 10:10:00 | 20             | 0            | 1           | null                | 2020-01-01 10:15:00 |
      | 2          | 53             | 130     | 2020-01-01 10:20:00 | 90             | 0            | 2           | null                | 2020-01-01 10:25:00 |
    And the database has the following table "answers":
      | id   | author_id | participant_id | attempt_id | item_id | type       | answer       | created_at          |
      | 9001 | 51        | 51             | 1          | 111     | Submission | alice try 1  | 2020-01-01 10:05:00 |
      | 9002 | 51        | 51             | 2          | 111     | Submission | alice try 2  | 2020-01-01 11:05:00 |
      | 9003 | 51        | 51             | 3          | 130     | Submission | alice 130    | 2020-01-01 11:25:00 |
      | 9004 | 53        | 53             | 0          | 111     | Submission | bob try 1    | 2020-01-01 10:05:00 |
      | 9005 | 53        | 53             | 1          | 130     | Submission | bob 130 a    | 2020-01-01 10:12:00 |
      | 9006 | 53        | 53             | 2          | 130     | Submission | bob 130 b    | 2020-01-01 10:22:00 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 9001      | 40    | 2020-01-01 10:06:00 |
      | 9002      | 100   | 2020-01-01 11:06:00 |
      | 9003      | 100   | 2020-01-01 11:26:00 |
      | 9004      | 50    | 2020-01-01 10:06:00 |
      | 9005      | 20    | 2020-01-01 10:13:00 |
      | 9006      | 90    | 2020-01-01 10:23:00 |
    And the DB time now is "2020-01-01 12:00:00"

  Scenario: Export the first-attempt progress with the first-attempt answers only
    Given I am the user with id "21"
    When I send a GET request to "/groups/1/group-progress-with-answers-zip?parent_item_ids=100&attempt_view=first"
    Then the response code should be 200
    And the response header "Content-Type" should be "application/zip"
    And the response header "Content-Disposition" should be "attachment; filename=groups_progress_with_answers_for_group-1-and_child_items_of-100-first_attempt.zip"
    And the response should be a ZIP file containing the following files:
      """
        [
          {
            "filename": "group_progress.csv",
            "content": "Group name;Contest;1. Chapter 110;2. Task 130\nOur Class;45;45;10\n"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/alice/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":\"2020-01-01T10:20:00Z\",\"score\":40,\"submissions\":1,\"time_spent\":7200,\"validated\":false}"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/alice/0-1-40-9001.txt",
            "content": "alice try 1"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/bob/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":\"2020-01-01T10:10:00Z\",\"score\":50,\"submissions\":1,\"time_spent\":7200,\"validated\":false}"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/bob/0-0-50-9004.txt",
            "content": "bob try 1"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/alice/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":null,\"score\":0,\"submissions\":0,\"time_spent\":0,\"validated\":false}"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/bob/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":\"2020-01-01T10:15:00Z\",\"score\":20,\"submissions\":1,\"time_spent\":6600,\"validated\":false}"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/bob/0-1-20-9005.txt",
            "content": "bob 130 a"
          }
        ]
      """

  Scenario Outline: Export the best-across-attempts progress with all the answers (<query>)
    Given I am the user with id "21"
    When I send a GET request to "/groups/1/group-progress-with-answers-zip?parent_item_ids=100<query>"
    Then the response code should be 200
    And the response header "Content-Disposition" should be "attachment; filename=groups_progress_with_answers_for_group-1-and_child_items_of-100.zip"
    And the response should be a ZIP file containing the following files:
      """
        [
          {
            "filename": "group_progress.csv",
            "content": "Group name;Contest;1. Chapter 110;2. Task 130\nOur Class;75;75;95\n"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/alice/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":\"2020-01-01T11:10:00Z\",\"score\":100,\"submissions\":2,\"time_spent\":4200,\"validated\":true}"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/alice/0-1-40-9001.txt",
            "content": "alice try 1"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/alice/1-2-100-9002.txt",
            "content": "alice try 2"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/bob/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":\"2020-01-01T10:10:00Z\",\"score\":50,\"submissions\":1,\"time_spent\":7200,\"validated\":false}"
          },
          {
            "filename": "0-Contest-100/0-Chapter 110-110/0-Task 111-111/submissions/bob/0-0-50-9004.txt",
            "content": "bob try 1"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/alice/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":\"2020-01-01T11:30:00Z\",\"score\":100,\"submissions\":1,\"time_spent\":600,\"validated\":true}"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/alice/0-3-100-9003.txt",
            "content": "alice 130"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/bob/data.json",
            "content": "{\"hints_requested\":0,\"latest_activity_at\":\"2020-01-01T10:25:00Z\",\"score\":90,\"submissions\":2,\"time_spent\":6600,\"validated\":false}"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/bob/0-1-20-9005.txt",
            "content": "bob 130 a"
          },
          {
            "filename": "0-Contest-100/1-Task 130-130/submissions/bob/1-2-90-9006.txt",
            "content": "bob 130 b"
          }
        ]
      """
  Examples:
    | query              |
    |                    |
    | &attempt_view=best |
