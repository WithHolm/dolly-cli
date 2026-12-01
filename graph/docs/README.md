# The documentation of the Graph API

These files are the text of the *API* page of the portal. They are embedded in the program, and a test checks
that they fit the routes. This file is not a page.

One file is one page of the reference. To add a page, add a file. The portal needs no change.

    ---
    name: Users            the name of the page (required)
    order: 1               where it is in the list
    resource: users        the first part of the paths of the page. The default is the name of the file.
    covers: me=Signed-in user
                           more first parts for this page, and the section that their calls are in
    group: usage           a page about how to use the API (query options, batch, metadata). The default is a resource.
                           A page of usage with no calls is a guide, such as query-options.md.
                           start is the first page of the reference (start.md), with no heading above it.
    ---
    The text of the page, in markdown.

    ## GET /v1.0/users/{id}
    The text of one call. The title is the method and the path, as in the list of calls.

    ### Filtering
    A part of the call with a title.

- **Add to the generated text.** The portal makes some text from the code and the description of Graph.
  That is the forms of `$filter`, the query options, and what Graph lists. Do not copy them here. Write what is special about *this* call,
  for example a filter that Graph has and Dolly refuses.
- **Titles.** `### Filtering` and `### Search` show next to the generated text for `$filter` and `$search`.
  `### Example` is the example of the call (below). Any other title is a heading of its own.
- **Example.** Two `http` blocks: the request, then the status line and, if the reader needs something from it,
  the body of the answer. The page shows it closed, and *Copy as curl* sends it.

      ```http
      POST {base}/v1.0/groups/{group-id}/members/$ref
      Content-Type: application/json

      { "@odata.id": "{base}/v1.0/directoryObjects/{user-id}" }
      ```
      ```http
      HTTP/1.1 204 No Content
      ```

  `{base}` is the address of the page: the running Dolly in the portal, `https://graph.microsoft.com` on the
  static site. `{group-id}`, `{user-id}`, and `{member-id}` (a member of that group) are objects of the data.
  The portal fills them. The static site shows them as they are. `{future-date}` is a date two days from now.
  The page makes it when it shows the text of a call. A test sends every example to Dolly, and it must get its status.
- **Only a call that exists** can have text. A test fails for a title that does not match a route, and for a route
  with no page. A call with no text is fine: its one-line summary comes from the code.
- **Write in short, simple sentences** (ASD-STE100), and only what you checked against a running Dolly.

A link to another file of the repository is a relative path, such as `[permissions](../../docs/permissions.md)`.
The page links it to the file on GitHub. `/api/organization` links to a page of the reference.

While you write, run a `dev` build with `--docs graph/docs`. Dolly reads the files from that folder at each
reload of the page, so you do not rebuild. A release build has no such flag.
