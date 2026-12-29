# Notifications

A channel is a place where CMDsmtp tells you that something needs you. You can have several, each with its own events.

## Add a channel

1. Choose **New channel** and its **Kind**.
2. Enter what the kind needs:

   | Kind | What to enter |
   | --- | --- |
   | Email | A recipient, and a sender address that your provider accepts |
   | Telegram | The token of a bot from @BotFather, and the number of the chat. Write to the bot once first |
   | Microsoft Teams | The address of a workflow that posts to a channel when a webhook request arrives |
   | Slack, Discord | The address of a webhook |
   | ntfy | The address of your topic. Choose a name that nobody guesses |
   | Webhook | An address of your own. It gets a POST with `event`, `title`, `text` and `time` as JSON |

3. Tick the **events** that this channel should hear about, and save.
4. Choose **Send test notification**.

Tokens and addresses are stored encrypted and never shown again.

> **Example:** An email goes through your own providers. If none of them works, it can't leave either. So add a second channel of another kind, such as ntfy.

## Events

The same event about the same thing is told at most once in 30 minutes. If it happens again in between, the next message says how often.

*Mail failed* is told once the number of failed mails in an hour reaches the one under [Settings](settings.md#notifications).
