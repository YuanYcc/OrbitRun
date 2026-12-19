# OrbitRun optional AI route advisor

This developer CLI sends **one potentially billed request** to the
[OpenAI Responses API](https://developers.openai.com/api/reference/resources/responses/methods/create).
It is off by default, does not read existing Codex credentials or the
`OPENAI_API_KEY` environment variable, and is not a runner. No API call is made
by opening the planner or by copying or pasting a ranking.

1. In the desktop planner, prepare a prompt, select **Show JSON for optional advisor CLI**, then copy the text into
   `ranking-input.json`. Review what will leave your machine. Only include the
   task role, an optional sanitized summary, candidate aliases, platform names
   and model IDs. Omit account names, paths, source code, prompts and secrets.
   The CLI rejects recognizable secrets, but that check cannot catch all private
   data. You can use an empty summary.
2. Build with `go build -o orbitrun-advisor ./cmd/orbitrun-advisor`. Set only
   `ORBITRUN_ADVISOR_API_KEY` through your environment for this process. Choose
   the provider model ID explicitly and run:

   ```sh
   ./orbitrun-advisor --model YOUR_MODEL_ID --allow-paid < ranking-input.json > ranking.json
   ```

3. On success paste `ranking.json` into the original planner review. It
   remains an untrusted suggestion. OrbitRun must check eligibility, plan
   identity and authorization again. A suggestion cannot start a task,
   grant permission, estimate a quota or authorize handoff.

Example input:

```json
{"role":"review","summary":"Review a concurrency design","candidates":[{"alias":1,"platform":"codex","model":"gpt-6.2-sol"},{"alias":2,"platform":"claude","model":"sonnet"}]}
```

The CLI accepts the four planner roles and at most four candidates. Its output
is only a full permutation, such as `{"order":[2,1]}`. The call disables tools,
sets `store: false` and limits generated output to 256 tokens. This is an output
limit, not a guarantee of a dollar amount, and provider data-retention terms
still apply. Responses with extra instructions, unknown or repeated aliases,
or missing candidates fail without retry, redirecting, model fallback, or
printing the provider response body. This adapter was verified using a mock
HTTP transport; no provider request was sent in tests.
