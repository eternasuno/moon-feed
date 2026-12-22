# Moonfeed core business rules
#
# Glossary
#   Feed: reusable configuration of an upstream RSS/Atom feed: name, URL and N. Items are never stored.
#   N: maximum item count taken from a feed; follows the global default unless overridden per feed
#   Script: a Lua 5.5 program with a name, code, a status, an interval, resource limits and 0..n selected feeds; it owns one output RSS
#   Run: one execution of a script's saved code; the script reads its selected feeds through ctx.feeds()
#   Script shape: the whole file is the entry point; the only global is ctx, and a top-level return yields the feed
#   Trial run: an execution of a draft from the editor; never publishes and never writes the cache (LLM usage is still counted)
#   Item ID: lowercase hex SHA-256 over the feed ID and title, description, content, link of an upstream item,
#     each field length-prefixed; a missing or empty upstream field is nil; unique across feeds; exposed as item.id
#   Cache: per-script key/value store used through ctx.cache(key, fn)
#   Output: the RSS rendered from the latest successful run of a script
#   Time: integer UTC milliseconds everywhere in Lua
#
# Not covered here (see feed-moon.md and design.md): ctx.http.fetch / ctx.html.extract / ctx.html.select / ctx.llm.generate /
# ctx.sleep, settings, run history.

Feature: Moonfeed core business

  Rule: Managing feeds

    Scenario: Add a feed
      When the user saves a new feed with a URL
      Then the system fetches the URL once and rejects saving with the reason if the fetch fails
      And N follows the global default, so changing the default applies to it at the next run
      And N can be overridden per feed and switched back to following the default

    Scenario: Delete a feed selected by scripts
      Given feed F is selected by scripts P and Q
      When the user deletes F
      Then the confirmation lists P and Q and says their published outputs change only after their next successful run
      And F is removed from the selections of P and Q
      And the published outputs of P and Q stay unchanged

  Rule: Scheduling runs

    Scenario: First run right after creation
      When the user creates script P with the default active status
      Then P runs at the scheduler's next poll even if it selects no feeds

    Scenario: Interval counts from the end of the previous run
      Given script P has an interval of 60 minutes
      When a run of P starts at 10:00 and finishes at 11:10
      Then the next run of P is due at 12:10
      And no run is scheduled while P is running, so at most one instance runs

    Scenario: Changing the interval
      Given P last finished at 10:00 and is active and idle
      When the user changes its interval to 30 minutes at 10:10
      Then the next run is due at 10:30
      When the user instead changes it to 15 minutes at 10:20
      Then P runs at the next poll, because 10:15 has passed
      And a running script uses the new interval when it finishes

    Scenario: Following the default interval
      Given active script P follows the global default interval of 60 minutes and last finished at 10:00
      When the default changes to 120 minutes
      Then the next run is still due at 11:00
      And the run finishing after it schedules the following run 120 minutes later
      When the user overrides P's interval and later switches it back to the default
      Then the change moves the next run like any other interval change

    Scenario: Restart
      Given a run of active script P was in progress when the service stopped
      When the service starts
      Then that run is recorded as failed, finishing at the restart time
      And the next run of P is due one interval later

    Scenario: Global concurrency defers scheduled runs
      Given the global concurrency limit is 2 and two runs or trial runs are executing
      When another script's scheduled run is due
      Then it stays due and starts on a later poll once a slot is free

    Scenario: Global concurrency queues trial runs
      Given the global concurrency limit is 2 and two runs or trial runs are executing
      When the user starts a trial run
      Then it waits until one of them finishes

  Rule: Running a script now

    Scenario: Run an active idle script now
      Given active script P has an interval of 60 minutes, last finished at 10:00 and is due at 11:00
      When the user runs P now at 10:20
      Then the next run of P is due at 10:20 and P runs at the scheduler's next poll
      And a run finishing at 10:26 schedules the following run at 11:26
      And the code, output, cache and run history are not changed by the request itself

    Scenario: Running an already due script now keeps its due time
      Given active idle script P is due at 10:10 and has not been claimed yet
      When the user runs P now at 10:20
      Then the request succeeds and P is still due at 10:10

    Scenario: A running script cannot be run now
      Given a run of P is executing
      When the user runs P now
      Then the request is rejected as a conflict and the running job is unchanged
      And the run finishing schedules the next run one interval later, with no extra run

    Scenario: A paused script cannot be run now
      Given P is paused
      When the user runs P now
      Then the request is rejected as a conflict
      And P stays paused with no next run time

    Scenario: Running an unknown script now
      When the user runs a script that does not exist now
      Then the request fails with not found

    Scenario: Running now still respects global concurrency
      Given the global concurrency limit is 2 and two runs or trial runs are executing
      When the user runs idle script P now
      Then P stays due and starts on a later poll once a slot is free

    Scenario: Later changes win over a run-now request
      Given the user ran active idle script P now and P has not been claimed yet
      When the user pauses P
      Then P has no next run time
      When the user instead changes P's effective interval
      Then the next run is rescheduled like any other interval change

  Rule: Pausing scripts

    Scenario: Pausing an idle script stops scheduled runs
      Given P is active and idle with a scheduled run
      When the user pauses P
      Then P has no next run time
      And P does not run when the scheduler polls at the former due time

    Scenario: Pausing during a run lets it finish without scheduling another
      Given a run of active script P is in progress
      When the user pauses P
      Then the run continues and commits its result as usual
      And P is idle with no next run time after the run finishes

    Scenario: Resuming a never-run script runs it at the next poll
      Given P is paused and has never run
      When the user resumes P
      Then P runs at the scheduler's next poll

    Scenario: Resuming after a finished run respects the interval
      Given P is paused and last finished at 10:00 with an interval of 60 minutes
      When the user resumes P at 10:30
      Then the next run is due at 11:00
      When the user instead resumes P at 11:30
      Then the next run is due at 11:30

    Scenario: Trial runs still work while a script is paused
      Given P is paused
      When the user trial-runs a valid draft for P
      Then the trial returns its result
      And P stays paused with no next run time

    Scenario: Changing the interval of a paused script schedules nothing
      Given P is paused and idle
      When the user changes P's interval
      Then P has no next run time

  Rule: Reading feed data with ctx.feeds()

    Scenario: Live fetch on first call
      Given P selects feeds F1 and F2, F1 created before F2
      When P calls ctx.feeds() for the first time in a run
      Then both are fetched live through the egress policy, using the configuration read when the run started
      And it returns { F1, F2 }, each with id, name, url, title, link, description and items
      And each item has id, title, link, description, content and pub_date

    Scenario: Repeated calls
      When P calls ctx.feeds() again in the same run
      Then the same data is returned without fetching again

    Scenario: No call, no fetch
      When a run of P never calls ctx.feeds()
      Then no feed is fetched

    Scenario: First N, then deduplicate
      Given N = 2 and the upstream lists A, A, B in that order
      When the input is built
      Then the fetched feed data contains only the first occurrence of A

    Scenario Outline: Field mapping
      Then <lua field> comes from <rss> in RSS and <atom> in Atom

      Examples:
        | lua field   | rss                 | atom      |
        | description | <description>       | <summary> |
        | content     | <content:encoded>   | <content> |

    Scenario: Missing values
      Given an upstream item has no publication date or an unparsable one
      Then its pub_date is nil, and any missing text field is nil

    Scenario: A script without feeds
      Given P selects no feed
      When P runs
      Then ctx.feeds() returns an empty array

    Scenario Outline: Any fetch failure fails the run
      Given P selects F1 and F2
      When ctx.feeds() fetches F2 and it <case>
      Then ctx.feeds() raises an error and the run fails, naming F2 and the reason
      And the output of P stays unchanged and no cache entry is deleted

      Examples:
        | case                                                       |
        | fails on the network or times out                          |
        | returns a non-2xx status                                   |
        | returns a body that is not a recognized RSS or Atom feed   |
        | exceeds the response size limit                            |

    Scenario: A valid empty feed is not a failure
      When F1 returns a valid feed with no items
      Then F1 appears in the result of ctx.feeds() with an empty items array

  Rule: Cache

    Scenario: Hit and miss
      When the script calls ctx.cache(k, fn) and k is not stored
      Then fn runs, its result is stored and returned
      When a later run calls ctx.cache(k, fn)
      Then the stored value is returned without calling fn, equal to what fn returned

    Scenario Outline: Values that are not stored
      When fn <outcome>
      Then <result>

      Examples:
        | outcome                                                     | result                                          |
        | returns nil                                                 | nil is returned and nothing is stored           |
        | returns false                                               | false is stored and later counts as a hit       |
        | raises an error                                             | nothing is stored and the error propagates      |
        | returns a function, NaN, invalid UTF-8 or a cyclic table    | the call raises an error                        |
        | returns a sparse array or a table mixing array and map keys | the call raises an error                        |

    Scenario: Cache at capacity
      Given P's total cache size limit is 2 MiB
      When P caches a value that fills the cache
      Then that value is stored and returned
      When fn returns a new value for another key
      Then the new value is returned but not stored, and the run continues

    Scenario: Each script uses its own cache size limit
      Given the global default cache size is 2 MiB and P overrides it with 1 MiB
      And Q follows the global default
      And both caches start empty
      When each script caches two distinct values under different keys, each encoded as 768 KiB
      Then P stores only the first value and still returns the second
      And Q stores both values

    Scenario: Sweep after a successful run
      Given P's cache holds k1 and k2
      When a run of P reads or writes only k1 and succeeds
      Then k2 is deleted in the same commit that publishes the output
      When a run of P fails
      Then nothing is deleted, and values it wrote stay stored

    Scenario: Saving a new script version keeps the cache
      When the user saves new code for P
      Then P's cache is kept and the next run can read it

    Scenario: The user deletes selected cache entries
      Given P's cache holds k1, k2 and k3, and Q's cache holds k1
      When the user deletes P's entries k1 and k2
      Then only k3 remains in P's cache and Q's k1 is untouched
      When a later run of P calls ctx.cache(k1, fn)
      Then fn runs and its result is stored again

    Scenario: Deleting entries while a run is in progress
      Given a run of P is in progress and has already read k1
      When the user deletes k1
      Then k1 is gone and the run still finishes normally
      And a value the run writes to k1 afterwards is stored again

  Rule: Return value and output

    Scenario: A valid return value publishes a complete feed
      When the script returns a channel with title, link, description and an items array
      And each item has guid, title, link, description and pubDate
      Then the output is replaced as a whole by this result, with no history merged

    Scenario: An empty feed is valid
      When the script returns a channel with an empty items array
      Then the output becomes that empty channel

    Scenario Outline: An invalid return value fails the whole run
      When the script returns <value>
      Then the run fails naming the item and field, and the output stays unchanged

      Examples:
        | value                                                    |
        | a channel without title                                  |
        | an item without guid                                     |
        | an item whose pubDate is not an integer                  |
        | two items with the same guid                             |
        | a guid containing a character forbidden in XML           |
        | items that are not a dense array                         |

    Scenario: Rendering
      Given P is public
      When the output RSS URL is requested
      Then RSS 2.0 is returned
      And the API's output URL and the feed's self link use the app origin
      And items keep the returned order, guid has isPermaLink="false", pubDate is RFC 822
      And text is escaped, and characters forbidden in XML are removed from fields other than guid

    Scenario: Unchanged content is not downloaded again
      Given a reader downloaded P's output with its ETag and Last-Modified
      When a later successful run of P returns the same content
      Then a conditional request with either validator returns 304
      And lastBuildDate keeps the time of the run that last changed the content
      But after a run that changes the content it returns the new output

    Scenario: Output before any success
      Given P is public and has never completed a successful run
      Then its output URL returns 404

    Scenario: A failed run keeps the previous output
      Given P published output O
      When a run of P fails for any reason
      Then O is still served to authorized readers, or to anyone if P is public
      And P shows the latest failure reason

    Scenario: Configuration changes during a run
      Given a run of P started
      When P's code, interval or selection, or the URL or N of a selected feed, changes before it commits
      Then the run still commits its own result as usual
      And the next run uses the new configuration

    Scenario: Script deleted during a run
      Given a run of P started
      When the user deletes P before the run commits
      Then the commit writes nothing
      And P's output URL stays 404

    Scenario: Deleting a script
      When the user deletes P
      Then P's cache is deleted and its output URL returns 404

  Rule: Output access

    Scenario: Public output is readable without credentials
      Given P published output O and output protection is off
      When an anonymous reader requests P's output URL
      Then O is served

    Scenario Outline: Protected output challenges missing or wrong credentials
      Given P published output O and output protection is on
      And the RSS username and password are configured
      When a reader requests P's output URL <credentials>
      Then the response is 401 with WWW-Authenticate: Basic realm="Moonfeed", charset="UTF-8"

      Examples:
        | credentials                  |
        | without Basic credentials    |
        | with wrong Basic credentials |

    Scenario: Protected output accepts configured Basic credentials
      Given P published output O and output protection is on
      And the RSS username and password are configured
      When a reader requests P's output URL with the configured Basic credentials
      Then O is served

    Scenario: An admin session does not grant access to a protected output
      Given P published output O and output protection is on
      And the RSS username and password are configured
      When a reader sends a valid admin session cookie to P's output URL without Basic credentials
      Then the response is 401 with the Basic challenge

    Scenario Outline: Protected output with unset credentials denies every reader
      Given P published output O and output protection is on
      And the RSS <field> is unset
      When a reader requests P's output URL using Basic with the remaining credential and an empty <field>
      Then the response is 401 with the Basic challenge

      Examples:
        | field    |
        | username |
        | password |

    Scenario: Protected output before any success
      Given P has output protection on and has never completed a successful run
      And the RSS username and password are configured
      When an anonymous reader requests P's output URL
      Then the response is 401 with the Basic challenge
      And a request with the configured Basic credentials returns 404

    Scenario: Output protection changes take effect immediately
      Given P published output O while output protection was off
      And the RSS username and password are configured
      When the user saves P with output protection on
      Then the next anonymous request to the same URL returns 401
      And a request with the configured Basic credentials still serves O
      When the user saves P with output protection off
      Then the next anonymous request serves O without a new run

  Rule: Path separation

    Scenario: One listener serves outputs, the API and the UI
      Given P published a public output
      Then its output URL serves the feed and /healthz returns 200
      And / serves the admin UI and /api/session returns 401 without a session

    Scenario: Reserved prefixes are not served by the UI
      Then an unknown path under /rss/ returns 404
      And an unknown path under /api/ returns 404 for a signed-in user
      And an unknown path under /external/ returns 404 with a valid API token

  Rule: External API access

    Scenario: Requests without a valid token are rejected
      When the external API is called without a token, with a malformed token or with an unknown token
      Then the response is 401 with the Bearer challenge

    Scenario: Sessions and tokens do not cross areas
      Given the user is signed in and holds a valid API token
      When the external API is called with only the session cookie
      Then the response is 401 with the Bearer challenge
      When the internal API or a protected output is requested with only the API token
      Then the response is 401

    Scenario: A token manages scripts like the UI
      Given a valid API token
      When it creates a script
      Then the script appears in the UI's script list and can be read back with its code
      When it saves code with a syntax error
      Then saving is rejected with the location of the error
      When it updates the script's code
      Then the script list shows the update

    Scenario: A token trial-runs a draft
      Given a valid API token and a selected feed
      When it trial-runs a draft
      Then the result matches a trial run from the UI
      And the output, the cache and the run history are unchanged

    Scenario: A token reads feeds and the script documentation
      Given a valid API token
      Then it can list the feeds and read the script documentation

    Scenario: A token stops working at its expiry
      Given a token that expires in one hour and a token without expiry
      When one hour passes
      Then the expiring token is rejected with 401 and the token without expiry still works

    Scenario: Deleting a token takes effect immediately
      Given a valid API token
      When the user deletes it
      Then its next request is rejected with 401

    Scenario: The token value is shown only once
      When the user creates a token
      Then the response contains the token value
      And listing tokens never returns any token value

  Rule: Saving scripts

    Scenario: Syntax check
      When the user saves code with a syntax error
      Then saving is rejected with the location of the error

    Scenario: Missing return
      When the script ends without returning a table
      Then the run fails as an invalid return value

  Rule: Trial run

    Scenario: Trial-run a draft
      When the user clicks "Trial run" in the editor
      Then the draft runs once over a live fetch of the selected feeds, with the same validation
      And the rendered result, logs and errors are shown
      And the output is unchanged and the draft is not saved

    Scenario: Trial runs read the cache without writing
      Given P's cache stores k
      When a trial run calls ctx.cache(k, fn) and ctx.cache(m, fn) twice for an absent m
      Then k returns the stored value, fn for m runs once in this trial, and nothing is written or marked as used

    Scenario: Trial and real runs are independent
      Given a real run of P is executing
      When the user starts a trial run of P
      Then both run, and neither causes the other to be skipped
