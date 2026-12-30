# Testing rules

**Test and preview** shows what would happen to a mail, without sending or storing it. It goes through the same steps as real mail, with the rules that are turned on now.

## Use an earlier mail

1. Choose the mail under **Use an earlier mail**. You can type to search. Or open it under **Mail** and choose **Test the current rules with this mail**.
2. The result appears at once. Change the recipients or the client if you like, and choose **Test** again.

The rules see the mail as it was received, not as it was sent. This works as long as its content is [kept](settings.md#keeping-mail), and each test is noted in the audit log.

## Use a message of your own

1. Choose a client and a listener, if your rules ask for them.
2. Enter the sender address and the recipients.
3. Under **Message**, change the example, or paste a whole mail with its headers. You find the source of a real mail in its window, on the tab **Raw**.
4. Choose **Test**.

There is one result for each way that the mail would take. It shows

- who would send it, and which routing rule decided that,
- what each transform rule changed, and which ones matched without changing anything,
- which recipients get nothing, for example because they are on the [suppression list](suppressions.md),
- the mail **After the rules** and **Before**, as people see it, and its source compared line by line.

A warning appears if no provider could send the mail, if the provider may refuse its sender address, or if Gmail may [replace it](transform-rules.md#replace-the-sender).
