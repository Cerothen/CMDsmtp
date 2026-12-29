# Testing rules

**Test a message** shows what would happen to a mail, without sending or storing it. It goes through the same steps as real mail.

## Test a message

1. Choose a client and a listener, if your rules ask for them.
2. Enter the sender address and the recipients.
3. Under **Message**, change the example, or paste a whole mail with its headers. You find the source of a real mail in its window, on the tab **Raw**.
4. Choose **Test**.

There is one result for each way that the mail would take. It shows

- who would send it, and which routing rule decided that,
- what each transform rule changed,
- which recipients get nothing, for example because they are on the [suppression list](suppressions.md),
- the mail before and after, line by line.

A warning appears if no provider could send the mail, or if the provider may refuse its sender address.
