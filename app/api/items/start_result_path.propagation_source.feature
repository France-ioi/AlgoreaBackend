Feature: Start results for an item path - propagation source
  Background:
    Given the application config is:
      """
      propagation:
        async: true
      """
    And the database has the following table "groups":
      | id | type  | root_activity_id |
      | 91 | Other | 50               |
    And the database has the following users:
      | group_id | login |
      | 111      | jane  |
    And the database has the following table "groups_groups":
      | parent_group_id | child_group_id |
      | 91              | 111            |
    And the groups ancestors are computed
    And the database has the following table "items":
      | id | url                                                                     | type | allows_multiple_attempts | default_language_tag |
      | 50 | http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936 | Task | 1                        | fr                   |
    And the database has the following table "permissions_generated":
      | group_id | item_id | can_view_generated       |
      | 111      | 50      | content_with_descendants |
    And the database has the following table "attempts":
      | id | participant_id | root_item_id | created_at          | ended_at | allows_submissions_until |
      | 0  | 111            | null         | 2019-05-30 11:00:00 | null     | 9999-12-31 23:59:59      |

  Scenario: Starting a result path records the request id as the source of queued propagation
    Given I am the user with id "111"
    When I send a POST request to "/items/50/start-result-path"
    Then the response code should be 200
    And an event "propagation_requested" should have been dispatched
    And the queued propagation source should match the dispatched request id
