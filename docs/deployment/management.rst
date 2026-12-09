.. Patchwork - automated patch tracking system
.. Copyright (C) The Patchwork Contributors (see CONTRIBUTORS)
..
.. SPDX-License-Identifier: GPL-2.0-or-later

Management Commands
===================

.. program:: pw

All administrative tasks are performed through the :program:`pw` command.

.. option:: --version

   Print the patchwork version and exit.

.. option:: -S, --syslog

   Redirect logging to syslog.


Database
--------

``pw db sync``
~~~~~~~~~~~~~~

.. program:: pw db sync

Create or update the database schema. On a fresh database, this creates all
tables. On an existing one, it applies pending migrations.


``pw db status``
~~~~~~~~~~~~~~~~

.. program:: pw db status

List all database schema migrations and the date at which they were applied.


``pw db export``
~~~~~~~~~~~~~~~~

.. program:: pw db export

Export data from a Django 3.2 patchwork database as SQL statements. This is used
during migration from the Python version to the Go version. The output is
written to stdout. Foreign key constraints are disabled during the import
transaction to speed up bulk loading.

.. option:: --dialect <auto|postgres|mysql|sqlite>

   Target SQL dialect. By default, the dialect is detected from the database
   connection. PostgreSQL exports use the COPY protocol for speed; MySQL and
   SQLite exports use INSERT statements. Identifier quoting matches the target
   dialect. Override this when the target database differs from the source.

.. option:: -v, --verbose

   Also print the source database queries and their execution time on stderr.

Only the events from the last :confval:`[database].event-max-age`, counted
from the most recent event, are exported. Older events would be deleted by the
next :program:`pw admin gc` run anyway. Set it to `0s` to export all events.

The output is meant to be loaded into a fresh 4.0 database with the native
database client (`psql`, `mysql` or `sqlite3`).


CSRF Signing Key
----------------

``pw admin csrf regenerate``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin csrf regenerate

Generate a new CSRF signing key in the database. This invalidates open forms.
Restart all :program:`pw http` instances after running the command: each
instance keeps the signing key in memory until restart. Restart them together
to avoid serving forms signed with different keys.

.. option:: -f, --force

   Skip the confirmation prompt.


User Management
---------------

``pw admin user list``
~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin user list

List all users.

``pw admin user create -u <username> -e <email>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin user create

Create a new user. Prompts for a password interactively.

.. option:: -u, --username <username>

   Username.

.. option:: -e, --email <email>

   Email address.

.. option:: --admin

   Grant admin privileges.

``pw admin user update <username> ...``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin user update

Update a user's username (``--new-username``), email, first and last names,
admin and active status, and display/email preferences. Pass ``--no-admin``,
``--no-active``, ``--no-send-email``, or ``--no-show-ids`` to turn off a flag.
Use ``pw admin user passwd`` to change the password.

.. option:: <username>

   Current username.

.. option:: --new-username <username>

   Change the username.

.. option:: --email <email>

   Change the email address.

.. option:: --first-name <name>

   Change the first name.

.. option:: --last-name <name>

   Change the last name.

.. option:: --admin, --no-admin

   Grant or revoke admin privileges.

.. option:: --active, --no-active

   Allow or disable login.

.. option:: --send-email, --no-send-email

   Enable or disable notification emails.

.. option:: --show-ids, --no-show-ids

   Show or hide IDs in lists.

.. option:: --items-per-page <number>

   Set a positive number of items per page.

``pw admin user delete <username>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin user delete

Delete a user.

.. option:: <username>

   Username to delete.

.. option:: -f, --force

   Skip confirmation.

``pw admin user passwd <username>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin user passwd

Change a user's password interactively.

.. option:: <username>

   Username to change password for.


Project Management
------------------

``pw admin project list``
~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin project list

List all projects.

``pw admin project show <linkname>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin project show

Show full details for a project.

.. option:: <linkname>

   Project linkname.

``pw admin project create -n <name> -l <linkname> -e <email>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin project create

Create a new project.

.. option:: -n, --name <name>

   Display name (required).

.. option:: -l, --linkname <linkname>

   URL-safe identifier (required).

.. option:: -i, --list-id <id>

   Mailing list ID (required).

.. option:: -e, --list-email <email>

   Mailing list email address (required).

.. option:: --web-url <url>

   Project website URL.

.. option:: --scm-url <url>

   Source code management URL.

.. option:: --webscm-url <url>

   Web SCM URL.

.. option:: --list-archive-url <url>

   List archive URL.

.. option:: --list-archive-url-format <format>

   List archive URL format string.

.. option:: --subject-match <regex>

   Subject filter regex.

.. option:: --commit-url-format <format>

   Commit URL format string.

.. option:: --nav-html <html>

   Navigation HTML.

.. option:: --send-notifications, --no-send-notifications

   Enable or disable patch state email notifications (disabled by default).

.. option:: --use-tags, --no-use-tags

   Enable or disable patch tags (disabled by default).

.. option:: --show-dependencies, --no-show-dependencies

   Enable or disable series dependencies (disabled by default).

.. option:: --auto-supersede, --no-auto-supersede

   Enable or disable automatic superseding of older patches (disabled by
   default).

``pw admin project update <linkname> ...``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin project update

Update an existing project's fields.

Boolean options can be disabled with their ``--no-`` forms. Optional text
fields can be cleared by passing an empty string.

.. option:: <linkname>

   Project linkname.

.. option:: -n, --name <name>

   Display name.

.. option:: --new-linkname <linkname>

   New project linkname.

.. option:: --list-id <id>

   Mailing list ID.

.. option:: --list-email <email>

   Mailing list email address.

.. option:: --web-url <url>

   Project website URL.

.. option:: --scm-url <url>

   Source code management URL.

.. option:: --webscm-url <url>

   Web SCM URL.

.. option:: --list-archive-url <url>

   List archive URL.

.. option:: --list-archive-url-format <format>

   List archive URL format string.

.. option:: --subject-match <regex>

   Subject filter regex.

.. option:: --commit-url-format <format>

   Commit URL format string.

.. option:: --nav-html <html>

   Navigation HTML.

.. option:: --send-notifications, --no-send-notifications

   Enable or disable patch state email notifications.

.. option:: --use-tags, --no-use-tags

   Enable or disable patch tags.

.. option:: --show-dependencies, --no-show-dependencies

   Enable or disable series dependencies.

.. option:: --auto-supersede, --no-auto-supersede

   Enable or disable automatic superseding of older patches.

``pw admin project delete <linkname>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin project delete

Delete a project.

.. option:: <linkname>

   Project linkname.

.. option:: -f, --force

   Skip confirmation.


States
------

``pw admin state list``
~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin state list

List all patch states.

``pw admin state create -n <name> -s <slug> -o <ordering>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin state create

Create a new state.

.. option:: -n, --name <name>

   State name (required).

.. option:: -s, --slug <slug>

   URL-safe slug (required).

.. option:: -o, --ordering <number>

   Sort order (required).

.. option:: --action-required

   Whether this state requires action.

``pw admin state update <slug> ...``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin state update

Update a state's name, slug, ordering, or action-required flag.

.. option:: <slug>

   Current state slug.

.. option:: --name <name>

   Change the state name.

.. option:: --new-slug <slug>

   Change the state slug.

.. option:: --ordering <number>

   Change the sort order.

.. option:: --action-required, --no-action-required

   Enable or disable the action-required flag.

``pw admin state delete <slug>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin state delete

Delete a state.

.. option:: <slug>

   State slug to delete.

.. option:: -f, --force

   Skip confirmation.


Tags
----

``pw admin tag list``
~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin tag list

List all tags.

``pw admin tag create -n <name> -a <abbrev> -p <pattern>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin tag create

Create a new tag.

.. option:: -n, --name <name>

   Tag name (required).

.. option:: -p, --pattern <regex>

   Regex pattern to match (required).

.. option:: -a, --abbrev <abbrev>

   Short abbreviation (required).

.. option:: --show-column

   Show in list columns (default: true).

``pw admin tag update <name> ...``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin tag update

Update a tag's name, pattern, abbreviation, or list-column setting.

.. option:: <name>

   Current tag name.

.. option:: --new-name <name>

   Change the tag name.

.. option:: --pattern <regex>

   Change the matching pattern.

.. option:: --abbrev <abbrev>

   Change the abbreviation.

.. option:: --show-column, --no-show-column

   Show or hide the tag in list columns.

``pw admin tag delete <name>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin tag delete

Delete a tag.

.. option:: <name>

   Tag name to delete.

.. option:: -f, --force

   Skip confirmation.


Maintainers
-----------

``pw admin maintainer list <project>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin maintainer list

List maintainers for a project.

.. option:: <project>

   Project linkname.

``pw admin maintainer add <project> <username>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin maintainer add

Add a maintainer to a project.

.. option:: <project>

   Project linkname.

.. option:: <username>

   Username to add as maintainer.

``pw admin maintainer remove <project> <username>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin maintainer remove

Remove a maintainer from a project.

.. option:: <project>

   Project linkname.

.. option:: <username>

   Username to remove.


Delegation Rules
----------------

``pw admin delegate-rule list <project>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin delegate-rule list

List autodelegation rules for a project.

.. option:: <project>

   Project linkname.

``pw admin delegate-rule create``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin delegate-rule create

Create a delegation rule.

.. option:: --project <linkname>

   Project linkname (required).

.. option:: --user <username>

   Delegate username (required).

.. option:: --path <pattern>

   File path pattern (required).

.. option:: --priority <number>

   Rule priority; lower values are higher priority (default: 0).

``pw admin delegate-rule update <id> ...``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin delegate-rule update

Update a rule's project, delegate, path, or priority.

.. option:: <id>

   Rule ID.

.. option:: --project <linkname>

   Move the rule to another project.

.. option:: --user <username>

   Change the delegate.

.. option:: --path <pattern>

   Change the file path pattern.

.. option:: --priority <number>

   Change the rule priority. Zero is valid.

``pw admin delegate-rule delete <id>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin delegate-rule delete

Delete a delegation rule.

.. option:: <id>

   Rule ID to delete.

.. option:: -f, --force

   Skip confirmation.


Webhooks
--------

``pw admin webhook list [<project>]``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin webhook list

List webhooks.

.. option:: <project>

   Project linkname. When omitted, list webhooks for all projects.

``pw admin webhook create --project <linkname> --url <url> --user <username>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin webhook create

Create a webhook.

.. option:: --project <linkname>

   Project linkname (required).

.. option:: --user <username>

   Creator username (required).

.. option:: --url <url>

   Webhook endpoint URL (required).

.. option:: --secret <secret>

   Secret for HMAC signatures.

.. option:: --events <events>

   Comma-separated event categories, or ``*`` for all. Use ``?`` to list all
   supported events (default: ``*``).

.. option:: --active, --no-active

   Whether the webhook is active (default: true).

``pw admin webhook update <id> ...``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin webhook update

Update a webhook.

.. option:: <id>

   Webhook ID.

.. option:: --url <url>

   Webhook endpoint URL.

.. option:: --secret <secret>

   Secret for HMAC signatures.

.. option:: --events <events>

   Comma-separated event categories, or ``*`` for all. Use ``?`` to list all
   supported events.

.. option:: --active, --no-active

   Whether the webhook is active.

``pw admin webhook delete <id>``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

.. program:: pw admin webhook delete

Delete a webhook.

.. option:: <id>

   Webhook ID to delete.

.. option:: -f, --force

   Skip confirmation.


Submission Cleanup
------------------

Use ``pw admin patch delete <id>``, ``pw admin cover delete <id>``,
``pw admin series delete <id>``, ``pw admin patch-comment delete <id>``,
``pw admin cover-comment delete <id>``, or ``pw admin person delete <id>``
to remove a single record by ID. Each command prompts for confirmation unless
``-f`` or ``--force`` is given. The REST API does not offer deletion.

Deletion follows the database relationships: deleting a patch or cover also
deletes its comments, while deleting a series leaves its patches in place
without series membership. A person referenced by submissions cannot be
deleted; delete those submissions first.


Garbage Collection
------------------

``pw admin gc``
~~~~~~~~~~~~~~~

.. program:: pw admin gc

Clean up expired sessions, stale email confirmations, inactive users with no
pending confirmation, and old events. Run this periodically via cron or
a systemd timer.

.. option:: --event-max-age <duration>

   Override :confval:`[database].event-max-age` for this run.


Email Ingress
-------------

``pw ingress``
~~~~~~~~~~~~~~

.. program:: pw ingress

Start the SMTP daemon for receiving emails (long-running service). When neither
:option:`--stdin` nor :option:`--mbox` is given, the daemon listens on the
address configured with :confval:`[ingress].listen`.

.. option:: -i, --stdin

   Read a single email from stdin and exit.

.. option:: -m, --mbox

   Read all emails in mbox format from stdin.

.. option:: -l, --list-id <id>

   Force List-ID value instead of reading it from email headers.


Configuration
-------------

``pw config``
~~~~~~~~~~~~~

.. program:: pw config

Print a default, annotated configuration file to stdout.

``pw config url``
~~~~~~~~~~~~~~~~~

.. program:: pw config url

Generate a database connection URL interactively.


HTTP Server
-----------

``pw http``
~~~~~~~~~~~

.. program:: pw http

Start the HTTP server exposing the web interface and REST API. The listen
address is controlled by :confval:`[http].listen` and other settings such as
:confval:`[http].base-url`, :confval:`[http].custom-css`, :confval:`[http].nav-html`
and :confval:`[http].footer-html`.
