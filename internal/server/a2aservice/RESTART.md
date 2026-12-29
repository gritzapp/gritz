Your run ended, but these A2A tasks are still open and the client is still
waiting on them:

{{range .Tasks -}}
- {{.ID}} (context {{.ContextID}}, opened {{.CreatedAt.UTC.Format "2006-01-02 15:04 UTC"}}
  {{- if .WaitingRun}}, was waiting: {{printf "%q" .StatusMessage}}{{end}}
  {{- if .StopChecks}}, reminder {{.StopChecks}} of {{$.MaxStopChecks}}{{end}})
{{end}}
Before you stop again, call update_a2a_task for each one:

- completed, failed or rejected, if it is finished. failed is the honest
  answer when you tried and could not finish: say what you tried and what
  stopped you.
- input-required, if you need something from the client.
- waiting, if you are stopping until something else happens. Say what.

One you leave unreported after its last reminder is marked failed.
