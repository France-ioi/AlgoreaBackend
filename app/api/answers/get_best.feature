Feature: Get a current answer
Background:
  Given the database has the following table "groups":
    | id  | name         | type  |
    | 13  | Team         | Team  |
    | 14  | Group B      | Class |
    | 15  | TeamNoAnswer | Team     |
    | 23  | Group C      | Class |
  And the database has the following users:
    | group_id | login        |
    | 11       | jdoe         |
    | 12       | jdoenoanswer |
    | 21       | manager      |
    | 100      | top          |
  And the database has the following table "groups_groups":
    | parent_group_id | child_group_id |
    | 14              | 11             |
    | 13              | 21             |
    | 15              | 21             |
    | 23              | 21             |
  And the groups ancestors are computed
  And the database has the following table "group_managers":
    | group_id | manager_id | can_watch_members |
    | 13       | 21         | true              |
    | 15       | 21         | true              |
  And the groups ancestors are computed
  And the database has the following table "items":
    | id  | default_language_tag |
    | 200 | fr                   |
    | 210 | fr                   |
  And the database has the following table "permissions_generated":
    | group_id | item_id | can_view_generated       | can_watch_generated |
    | 12       | 200     | content                  | answer              |
    | 13       | 200     | content                  | answer              |
    | 14       | 200     | content                  | none                |
    | 15       | 200     | content                  | answer              |
    | 23       | 210     | content_with_descendants | answer              |
  And the database has the following table "results":
    | attempt_id | participant_id | item_id |
    | 1          | 11             | 200     |
    | 2          | 11             | 200     |
    | 3          | 11             | 200     |
    | 1          | 13             | 200     |
    | 1          | 100            | 200     |
    | 1          | 13             | 210     |
    | 1          | 11             | 210     |
    | 1          | 100            | 210     |
    | 4          | 11             | 200     |
    | 5          | 11             | 200     |
    | 2          | 13             | 210     |
    | 2          | 100            | 210     |
  And the database has the following table "answers":
    | id  | author_id | participant_id | attempt_id | item_id | type       | state    | answer    | created_at          |
    | 101 | 11        | 11             | 1          | 200     | Submission | State101 | print(1)  | 2020-01-01 06:00:00 |
    | 102 | 11        | 11             | 2          | 200     | Submission | State102 | print(2)  | 2020-01-01 07:00:00 |
    | 103 | 11        | 11             | 3          | 200     | Submission | State103 | print(3)  | 2020-01-01 08:00:00 |
    | 104 | 11        | 11             | 3          | 200     | Submission | State104 | print(4)  | 2020-01-01 09:00:00 |
    | 105 | 11        | 13             | 1          | 200     | Submission | State105 | print(5)  | 2020-01-01 10:00:00 |
    | 106 | 11        | 13             | 1          | 210     | Submission | State106 | print(6)  | 2020-01-01 11:00:00 |
    | 107 | 11        | 13             | 1          | 210     | Submission | State107 | print(7)  | 2020-01-01 12:00:00 |
    | 108 | 11        | 13             | 1          | 210     | Submission | State108 | print(8)  | 2020-01-01 13:00:00 |
    | 109 | 11        | 11             | 1          | 210     | Submission | State109 | print(9)  | 2020-01-01 14:00:00 |
    | 110 | 100       | 100            | 1          | 200     | Submission | State110 | print(10) | 2020-01-01 15:00:00 |
    | 111 | 100       | 100            | 1          | 210     | Submission | State111 | print(11) | 2020-01-01 16:00:00 |
    | 112 | 11        | 11             | 1          | 200     | Current    | State112 | print(12) | 2020-01-01 06:30:00 |
    | 113 | 11        | 11             | 1          | 200     | Saved      | State113 | print(13) | 2020-01-01 06:31:00 |
    | 114 | 11        | 11             | 1          | 200     | Submission | State114 | print(14) | 2020-01-01 06:32:00 |
    | 115 | 11        | 11             | 4          | 200     | Submission | State115 | print(15) | 2020-01-01 17:00:00 |
    | 116 | 11        | 11             | 4          | 200     | Submission | State116 | print(16) | 2020-01-01 18:00:00 |
    | 117 | 11        | 11             | 5          | 200     | Submission | State117 | print(17) | 2020-01-01 19:00:00 |
    | 118 | 11        | 13             | 2          | 210     | Submission | State118 | print(18) | 2020-01-01 20:00:00 |
    | 119 | 100       | 100            | 2          | 210     | Submission | State119 | print(19) | 2020-01-01 21:00:00 |
  And the database has the following table "gradings":
    | answer_id | score | graded_at           |
    | 101       | 91    | 2020-01-01 06:00:01 |
    | 102       | 97    | 2020-01-01 07:00:01 |
    | 103       | 97    | 2020-01-01 08:00:01 |
    | 104       | 96    | 2020-01-01 09:00:01 |
    | 105       | 99    | 2020-01-01 10:00:01 |
    | 106       | 98    | 2020-01-01 11:00:01 |
    | 107       | 98    | 2020-01-01 12:00:01 |
    | 108       | 96    | 2020-01-01 13:00:01 |
    | 109       | 96    | 2020-01-01 14:00:01 |
    | 110       | 100   | 2020-01-01 15:00:01 |
    | 111       | 100   | 2020-01-01 16:00:01 |
    | 112       | 100   | 2020-01-01 06:30:01 |
    | 113       | 100   | 2020-01-01 06:31:01 |
    | 115       | 90    | 2020-01-01 17:00:01 |
    | 116       | 90    | 2020-01-01 18:00:01 |
    | 118       | 50    | 2020-01-01 20:00:01 |
    | 119       | 100   | 2020-01-01 21:00:01 |

  Scenario: User has access to the item and retrieves his best answer
    Given I am the user with id "11"
    When I send a GET request to "/items/200/best-answer"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    {
      "id": "103",
      "attempt_id": "3",
      "participant_id": "11",
      "score": 97.0,
      "answer": "print(3)",
      "state": "State103",
      "created_at": "2020-01-01T08:00:00Z",
      "type": "Submission",
      "item_id": "200",
      "author_id": "11",
      "graded_at": "2020-01-01T08:00:01Z"
    }
    """

  Scenario: Should return a 404 when user has access to the item but has no answer
    Given I am the user with id "12"
    When I send a GET request to "/items/200/best-answer"
    Then the response code should be 404

  Scenario: User has access to the item and retrieves the best answer given by watched_group_id
    Given I am the user with id "21"
    When I send a GET request to "/items/210/best-answer?watched_group_id=13"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    {
      "id": "107",
      "attempt_id": "1",
      "participant_id": "13",
      "score": 98.0,
      "answer": "print(7)",
      "state": "State107",
      "created_at": "2020-01-01T12:00:00Z",
      "type": "Submission",
      "item_id": "210",
      "author_id": "11",
      "graded_at": "2020-01-01T12:00:01Z"
    }
    """

  Scenario: Should return a 404 when user has access to the item but the watched_group_id has no answer
    Given I am the user with id "21"
    When I send a GET request to "/items/210/best-answer?watched_group_id=15"
    Then the response code should be 404

  Scenario: Self mode with attempt_id returns that attempt's best graded submission
    Given I am the user with id "11"
    When I send a GET request to "/items/200/best-answer?attempt_id=1"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    {
      "id": "101",
      "attempt_id": "1",
      "participant_id": "11",
      "score": 91.0,
      "answer": "print(1)",
      "state": "State101",
      "created_at": "2020-01-01T06:00:00Z",
      "type": "Submission",
      "item_id": "200",
      "author_id": "11",
      "graded_at": "2020-01-01T06:00:01Z"
    }
    """

  Scenario: Equally scored submissions of an attempt are broken by the most recent created_at
    Given I am the user with id "11"
    When I send a GET request to "/items/200/best-answer?attempt_id=4"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    {
      "id": "116",
      "attempt_id": "4",
      "participant_id": "11",
      "score": 90.0,
      "answer": "print(16)",
      "state": "State116",
      "created_at": "2020-01-01T18:00:00Z",
      "type": "Submission",
      "item_id": "200",
      "author_id": "11",
      "graded_at": "2020-01-01T18:00:01Z"
    }
    """

  Scenario: Watching mode with attempt_id returns that attempt, not the participant's overall best
    Given I am the user with id "21"
    When I send a GET request to "/items/210/best-answer?watched_group_id=13&attempt_id=2"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    {
      "id": "118",
      "attempt_id": "2",
      "participant_id": "13",
      "score": 50.0,
      "answer": "print(18)",
      "state": "State118",
      "created_at": "2020-01-01T20:00:00Z",
      "type": "Submission",
      "item_id": "210",
      "author_id": "11",
      "graded_at": "2020-01-01T20:00:01Z"
    }
    """

  Scenario: Another participant's answer with the same attempt id is not returned
    Given I am the user with id "21"
    When I send a GET request to "/items/210/best-answer?watched_group_id=13&attempt_id=1"
    Then the response code should be 200
    And the response body should be, in JSON:
    """
    {
      "id": "107",
      "attempt_id": "1",
      "participant_id": "13",
      "score": 98.0,
      "answer": "print(7)",
      "state": "State107",
      "created_at": "2020-01-01T12:00:00Z",
      "type": "Submission",
      "item_id": "210",
      "author_id": "11",
      "graded_at": "2020-01-01T12:00:01Z"
    }
    """

  Scenario: Should return a 404 when the attempt has no graded submission
    Given I am the user with id "11"
    When I send a GET request to "/items/200/best-answer?attempt_id=5"
    Then the response code should be 404
    And the response error message should contain "No answer found"

  Scenario: Should return a 404 when the attempt does not exist for the participant
    Given I am the user with id "11"
    When I send a GET request to "/items/200/best-answer?attempt_id=999"
    Then the response code should be 404
    And the response error message should contain "No answer found"

  Scenario: Should return a 404 when the watched participant has no graded submission on the attempt
    Given I am the user with id "21"
    When I send a GET request to "/items/210/best-answer?watched_group_id=13&attempt_id=999"
    Then the response code should be 404
    And the response error message should contain "No answer found"
