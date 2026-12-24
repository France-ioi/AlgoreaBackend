Feature: Save grading result - repeatable reports
  Background:
    Given the database has the following user:
      | login | group_id | default_language |
      | john  | 101      | en               |
    And the database has the following table "platforms":
      | id | regexp                                             | priority | public_key                |
      | 10 | http://taskplatform.mblockelet.info/task.html\?.*  | 2        | {{taskPlatformPublicKey}} |
    And the database has the following table "items":
      | id | platform_id | url                                                                     | validation_type | default_language_tag |
      | 50 | 10          | http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936 | All             | fr                   |
      | 60 | 10          | http://taskplatform.mblockelet.info/task.html?taskId=403449543672183937 | All             | fr                   |
      | 10 | null        | null                                                                    | AllButOne       | fr                   |
    And the database has the following table "items_strings":
      | item_id | language_tag | title        |
      | 50      | fr           | Chapitre A   |
      | 50      | en           | Chapter A    |
    And the database has the following table "item_dependencies":
      | item_id | dependent_item_id | score |
      | 60      | 50                | 98    |
    And the database has the following table "items_items":
      | parent_item_id | child_item_id | child_order |
      | 10             | 50            | 0           |
      | 10             | 60            | 1           |
    And the database has the following table "items_ancestors":
      | ancestor_item_id | child_item_id |
      | 10               | 50            |
      | 10               | 60            |
    And the database has the following table "permissions_generated":
      | group_id | item_id | can_view_generated |
      | 101      | 50      | content            |
      | 101      | 60      | content            |
    And the server time is frozen

  Scenario: A second grading report with the same score succeeds and overwrites the grading time
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | validated_at        | latest_activity_at  |
      | 0          | 101            | 10      | 50             | 1           | null                | 2017-05-29 06:38:38 | 2019-05-30 11:00:00 |
      | 0          | 101            | 50      | 100            | 1           | 2017-05-29 06:38:38 | 2017-05-29 06:38:38 | 2019-05-30 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 123       | 100   | 2017-05-29 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "100",
        "idUserAnswer": "123"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the response body should be, in JSON:
      """
      {
        "data": {
          "validated": true,
          "unlocked_items": []
        },
        "message": "created",
        "success": true
      }
      """
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 123       | 100   | 1                                                |
    And the table "results" should remain unchanged
    And an event "grade_saved" should have been dispatched with:
      """
      {"answer_id": "123", "participant_id": "101", "attempt_id": "0", "item_id": "50", "validated": true, "caller_id": "101", "score": 100, "score_improved": false}
      """

  Scenario: A second grading report with a higher score updates the result
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | latest_activity_at  |
      | 0          | 101            | 10      | 20             | 1           | null                | 2019-05-30 11:00:00 |
      | 0          | 101            | 50      | 40             | 1           | 2017-05-29 06:38:38 | 2019-05-30 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 123       | 40    | 2017-05-29 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "80",
        "idUserAnswer": "123"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the response body should be, in JSON:
      """
      {
        "data": {
          "validated": false,
          "unlocked_items": []
        },
        "message": "created",
        "success": true
      }
      """
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 123       | 80    | 1                                                |
    And the table "results" should be:
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | validated | score_obtained_at   | validated_at |
      | 0          | 101            | 10      | 40             | 1           | 0         | null                | null         |
      | 0          | 101            | 50      | 80             | 1           | 0         | 2017-05-29 06:38:38 | null         |
    And an event "grade_saved" should have been dispatched with:
      """
      {"answer_id": "123", "participant_id": "101", "attempt_id": "0", "item_id": "50", "validated": false, "caller_id": "101", "score": 80, "score_improved": true}
      """

  Scenario: A second grading report with a lower score recomputes the result from the latest grading
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | validated_at        | latest_activity_at  |
      | 0          | 101            | 10      | 50             | 1           | null                | 2017-05-29 06:38:38 | 2019-05-30 11:00:00 |
      | 0          | 101            | 50      | 100            | 1           | 2017-05-29 06:38:38 | 2017-05-29 06:38:38 | 2019-05-30 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 123       | 100   | 2017-05-29 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "40",
        "idUserAnswer": "123"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the response body should be, in JSON:
      """
      {
        "data": {
          "validated": false,
          "unlocked_items": []
        },
        "message": "created",
        "success": true
      }
      """
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 123       | 40    | 1                                                |
    And the table "results" should be:
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | validated | score_obtained_at   | validated_at |
      | 0          | 101            | 10      | 20             | 1           | 0         | null                | null         |
      | 0          | 101            | 50      | 40             | 1           | 0         | 2017-05-29 06:38:38 | null         |
    And an event "grade_saved" should have been dispatched with:
      """
      {"answer_id": "123", "participant_id": "101", "attempt_id": "0", "item_id": "50", "validated": false, "caller_id": "101", "score": 40, "score_improved": false}
      """

  Scenario: Lowering one answer keeps the result as the best over every answer of the attempt
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | latest_activity_at  |
      | 0          | 101            | 10      | 45             | 1           | null                | 2019-05-30 11:00:00 |
      | 0          | 101            | 50      | 90             | 1           | 2017-05-30 06:38:38 | 2019-05-30 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
      | 124 | 101       | 101            | 0          | 50      | 2017-05-30 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 123       | 70    | 2017-05-29 06:38:38 |
      | 124       | 90    | 2017-05-30 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "40",
        "idUserAnswer": "124"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 123       | 70    | 0                                                |
      | 124       | 40    | 1                                                |
    And the table "results" should be:
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | validated | score_obtained_at   | validated_at |
      | 0          | 101            | 10      | 35             | 1           | 0         | null                | null         |
      | 0          | 101            | 50      | 70             | 1           | 0         | 2017-05-29 06:38:38 | null         |

  Scenario Outline: Score edit rules still apply when a lower score recomputes the result
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | latest_activity_at  | score_edit_rule   | score_edit_value   |
      | 0          | 101            | 10      | 40             | 1           | null                | 2019-05-30 11:00:00 | null              | null               |
      | 0          | 101            | 50      | 80             | 1           | 2017-05-29 06:38:38 | 2019-05-30 11:00:00 | <score_edit_rule> | <score_edit_value> |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 123       | 80    | 2017-05-29 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "50",
        "idUserAnswer": "123"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 123       | 50    | 1                                                |
    And the table "results" should be:
      | attempt_id | participant_id | item_id | score_computed   | tasks_tried | validated |
      | 0          | 101            | 10      | <parent_score>   | 1           | 0         |
      | 0          | 101            | 50      | <score_computed> | 1           | 0         |
    Examples:
      | score_edit_rule | score_edit_value | score_computed | parent_score |
      | set             | 10               | 10             | 5            |
      | diff            | -10              | 40             | 20           |
      | diff            | 80               | 100            | 50           |

  Scenario: A later higher report does not list an already granted direct unlock
    Given the database has the following table "attempts":
      | id | participant_id |
      | 1  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | latest_activity_at  |
      | 1          | 101            | 60      | 99             | 1           | 2017-05-29 06:38:38 | 2019-05-29 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 124 | 101       | 101            | 1          | 60      | 2017-05-29 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 124       | 99    | 2017-05-29 06:38:38 |
    And the database has the following table "permissions_granted":
      | group_id | item_id | source_group_id | origin         | can_view | can_enter_from      | can_enter_until     | latest_update_at    |
      | 101      | 50      | 101             | item_unlocking | content  | 9999-12-31 23:59:59 | 9999-12-31 23:59:59 | 2019-05-30 11:00:00 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "60",
        "idAttempt": "101/1",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183937",
        "score": "100",
        "idUserAnswer": "124"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the response body should be, in JSON:
      """
      {
        "data": {
          "validated": true,
          "unlocked_items": []
        },
        "message": "created",
        "success": true
      }
      """
    And the table "permissions_granted" should be:
      | group_id | item_id | source_group_id | origin         | can_view |
      | 101      | 50      | 101             | item_unlocking | content  |

  Scenario: Unlocks already granted stay granted after a lower score
    Given the database has the following table "attempts":
      | id | participant_id |
      | 1  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | latest_activity_at  |
      | 1          | 101            | 60      | 99             | 1           | 2017-05-29 06:38:38 | 2019-05-29 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 124 | 101       | 101            | 1          | 60      | 2017-05-29 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 124       | 99    | 2017-05-29 06:38:38 |
    And the database has the following table "permissions_granted":
      | group_id | item_id | source_group_id | origin         | can_view | can_enter_from      | can_enter_until     | latest_update_at    |
      | 101      | 50      | 101             | item_unlocking | content  | 9999-12-31 23:59:59 | 9999-12-31 23:59:59 | 2019-05-30 11:00:00 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "60",
        "idAttempt": "101/1",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183937",
        "score": "40",
        "idUserAnswer": "124"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 124       | 40    | 1                                                |
    And the table "results" should be:
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | validated |
      | 1          | 101            | 60      | 40             | 1           | 0         |
    And the table "permissions_granted" should be:
      | group_id | item_id | source_group_id | origin         | can_view |
      | 101      | 50      | 101             | item_unlocking | content  |

  Scenario: Lowering an answer that is not the best leaves the result unchanged
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | latest_activity_at  |
      | 0          | 101            | 10      | 45             | 1           | null                | 2019-05-30 11:00:00 |
      | 0          | 101            | 50      | 90             | 1           | 2017-05-29 06:38:38 | 2019-05-30 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
      | 124 | 101       | 101            | 0          | 50      | 2017-05-30 06:38:38 |
    And the database has the following table "gradings":
      | answer_id | score | graded_at           |
      | 123       | 90    | 2017-05-29 06:38:38 |
      | 124       | 80    | 2017-05-30 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "40",
        "idUserAnswer": "124"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}"
      }
      """
    Then the response code should be 201
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 123       | 90    | 0                                                |
      | 124       | 40    | 1                                                |
    And the table "results" should remain unchanged
    And an event "grade_saved" should have been dispatched with:
      """
      {"answer_id": "124", "participant_id": "101", "attempt_id": "0", "item_id": "50", "validated": false, "caller_id": "101", "score": 40, "score_improved": false}
      """

  Scenario: The last of two sequential reports sets the stored score
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | latest_activity_at  |
      | 0          | 101            | 50      | 2019-05-30 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
    And "firstScoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "90",
        "idUserAnswer": "123"
      }
      """
    And "secondScoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "50",
        "idAttempt": "101/0",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
        "score": "40",
        "idUserAnswer": "123"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{firstScoreToken}}"
      }
      """
    Then the response code should be 201
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{secondScoreToken}}"
      }
      """
    Then the response code should be 201
    And the table "gradings" should be:
      | answer_id | score | ABS(TIMESTAMPDIFF(SECOND, graded_at, NOW())) < 3 |
      | 123       | 40    | 1                                                |
    And the table "results" should be:
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | validated |
      | 0          | 101            | 50      | 40             | 1           | 0         |
