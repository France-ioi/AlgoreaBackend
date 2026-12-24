Feature: Save grading result - items_unlocked events
  Background:
    Given the application config is:
      """
      propagation:
        async: true # leave ancestor work queued so request-path events stay isolated
      """
    And the database has the following user:
      | login | group_id | default_language |
      | john  | 101      | en               |
    And the database has the following table "groups":
      | id  | name | type |
      | 201 | team | Team |
    And the database has the following table "groups_groups":
      | parent_group_id | child_group_id |
      | 201             | 101            |
    And the groups ancestors are computed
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
      | 201      | 50      | content            |
      | 201      | 60      | content            |
    And the server time is frozen

  Scenario: A save-grade that newly grants a direct unlock dispatches items_unlocked
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
      | 1  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_obtained_at   | latest_activity_at  |
      | 0          | 101            | 50      | 2017-04-29 06:38:38 | 2019-05-30 11:00:00 |
      | 1          | 101            | 60      | 2017-05-29 06:38:38 | 2019-05-29 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
      | 124 | 101       | 101            | 1          | 60      | 2017-05-29 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "60",
        "idAttempt": "101/1",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183937",
        "score": "99",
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
    And an event "items_unlocked" should have been dispatched with:
      """
      {
        "participant_id": "101",
        "unlock_source_item_id": "60",
        "unlocked_item_ids": ["50"],
        "direct": true,
        "submitter_id": "101",
        "displays_unlocks": false,
        "answer_id": "124",
        "attempt_id": "1"
      }
      """
    And an event "grade_saved" should have been dispatched with:
      """
      {"answer_id": "124", "participant_id": "101", "attempt_id": "1", "item_id": "60", "validated": false, "caller_id": "101", "score": 99, "score_improved": true}
      """

  Scenario: displays_unlocks true is copied onto the direct items_unlocked event
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
      | 1  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_obtained_at   | latest_activity_at  |
      | 0          | 101            | 50      | 2017-04-29 06:38:38 | 2019-05-30 11:00:00 |
      | 1          | 101            | 60      | 2017-05-29 06:38:38 | 2019-05-29 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
      | 124 | 101       | 101            | 1          | 60      | 2017-05-29 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "60",
        "idAttempt": "101/1",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183937",
        "score": "99",
        "idUserAnswer": "124"
      }
      """
    When I send a POST request to "/items/save-grade" with the following body:
      """
      {
        "score_token": "{{scoreToken}}",
        "displays_unlocks": true
      }
      """
    Then the response code should be 201
    And an event "items_unlocked" should have been dispatched with:
      """
      {
        "participant_id": "101",
        "unlock_source_item_id": "60",
        "unlocked_item_ids": ["50"],
        "direct": true,
        "submitter_id": "101",
        "displays_unlocks": true,
        "answer_id": "124",
        "attempt_id": "1"
      }
      """

  Scenario: No items_unlocked event when the grade unlocks nothing
    Given the database has the following table "attempts":
      | id | participant_id |
      | 0  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | latest_activity_at  |
      | 0          | 101            | 50      | 2019-05-30 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 123 | 101       | 101            | 0          | 50      | 2017-05-29 06:38:38 |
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
    And no event "items_unlocked" should have been dispatched
    And an event "grade_saved" should have been dispatched with:
      """
      {"answer_id": "123", "participant_id": "101", "attempt_id": "0", "item_id": "50", "validated": true, "caller_id": "101", "score": 100, "score_improved": true}
      """

  Scenario: No items_unlocked event when the unlock permission was already granted
    Given the database has the following table "attempts":
      | id | participant_id |
      | 1  | 101            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_computed | tasks_tried | score_obtained_at   | latest_activity_at  |
      | 1          | 101            | 60      | 99             | 1           | 2017-05-29 06:38:38 | 2019-05-29 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 124 | 101       | 101            | 1          | 60      | 2017-05-29 06:38:38 |
    And the database has the following table "permissions_granted":
      | group_id | item_id | source_group_id | origin         | can_view |
      | 101      | 50      | 101             | item_unlocking | content  |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "60",
        "idAttempt": "101/1",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183937",
        "score": "99",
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
          "validated": false,
          "unlocked_items": []
        },
        "message": "created",
        "success": true
      }
      """
    And no event "items_unlocked" should have been dispatched

  Scenario: A team participant event lists current member_ids
    Given the database has the following table "attempts":
      | id | participant_id |
      | 1  | 201            |
    And the database has the following table "results":
      | attempt_id | participant_id | item_id | score_obtained_at   | latest_activity_at  |
      | 1          | 201            | 60      | 2017-05-29 06:38:38 | 2019-05-29 11:00:00 |
    And the database has the following table "answers":
      | id  | author_id | participant_id | attempt_id | item_id | created_at          |
      | 124 | 101       | 201            | 1          | 60      | 2017-05-29 06:38:38 |
    And "scoreToken" is a token signed by the task platform with the following payload:
      """
      {
        "idUser": "101",
        "idItemLocal": "60",
        "idAttempt": "201/1",
        "itemUrl": "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183937",
        "score": "99",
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
    And an event "items_unlocked" should have been dispatched with:
      """
      {
        "participant_id": "201",
        "unlock_source_item_id": "60",
        "unlocked_item_ids": ["50"],
        "direct": true,
        "submitter_id": "101",
        "displays_unlocks": false,
        "answer_id": "124",
        "attempt_id": "1",
        "member_ids": ["101"]
      }
      """
