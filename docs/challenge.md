# The Currywurst Machine v2

## Assignment

Thank you for taking the time to work on this assignment.
The goal of this exercise is to evaluate how you:

- Design clean backend systems
- Handle concurrency and shared state
- Think about production readiness and security
- Make pragmatic engineering trade-offs
- Reason about correctness and edge cases
  We expect the assignment to take ~4-8 hours.
  Please focus on correctness, clarity, and good decisions - not extra features.

## Important Notes

- Please use Golang.
- Please do not substantially exceed the requested scope.
- Third-party libraries should only be used if you have a strong reason.
- You can use AI tools. If you do, please include a short section in your README describing:
  - What you used them for
  - What parts you adapted manually
  - What design decisions are fully your own
- We will discuss your solution in a follow-up call.

## Part 1. The Function

You arrive at the Berlin office to get your beloved currywurst but the machine is broken.

The machine must:

- Return change using the lowest number of coins/notes possible
- Only use what is currently available in the register

## Implement:

Pay(priceCents int, inserted []Denomination) (change []Denomination, err error)

## Requirements

- Define appropriate denominations (EUR coins + notes).
- The register has limited inventory.
- If exact change cannot be returned with the available denominations, return an error.
- The solution must consider limited inventory (not infinite coins).
- Write unit tests for edge cases.
- Some behavioral aspects are intentionally left open. Please clearly document the
  assumptions you make and the reasoning behind your decisions.

We are evaluating

- Algorithm correctness
- Handling of constrained inventory
- Edge-case awareness
- Clarity of code and tests
- Ability to reason about correctness under ambiguous requirements

## Part 2. “Concurrywurst”

Business is booming. The owner installs multiple terminals, but all share a single central cash
register.
Initial state:

- The register contains 10 of each denomination.

Terminals can call Pay(...) concurrently.

## Requirements

- Ensure correctness under concurrent access.
- The register must never:
- Go negative
- Lose or duplicate money
- Clearly document how you ensure consistency.
- Provide evidence that your implementation is safe under concurrent access.
  We are evaluating
- Concurrency control strategy
- Consistency guarantees
- Awareness of race conditions
- Clean state modeling

##  Part 3. API
Expose the payment functionality via an API.
You may use the standard Go HTTP library or any minimal framework you prefer.

## Endpoint

`POST /pay`
Example request:

```json
{
  "price_cents": 350,
  "inserted": ["EUR_2", "EUR_1", "EUR_1"]
}
```

Example response:

```json
{
  "change": ["EUR_1", "EUR_0_50"]
}
```

## Requirements

- Validate inputs properly.
- Return meaningful HTTP error codes.
- Validate request inputs and handle invalid data appropriately.
- Provide instructions to run the service locally.
- Include a Dockerfile.
  We are evaluating
- API structure
- Error handling
- Input validation
- Production-minded design

## Part 4. Security

The currywurst machine is now used across multiple partner offices.

## Assume:

- The network may be hostile.
- Terminals may be compromised.
- Real money is involved.
  Provide a short security assessment.

## Requirements

- Provide a written assessment (1–2 pages max).
- Identify the top security risks for this system.
- Propose concrete mitigation strategies (not just high-level statements).
- Prioritize the mitigations (what would you implement first and why?).
- Describe what you would monitor in production to detect abuse.
- Keep it pragmatic, focus on realistic risks for this type of service.
  We are evaluating
- Practical threat modeling
- Understanding of secure API design
- Awareness of common attack vectors
- Ability to prioritize trade-offs in a real-world setting

## Part 5. Observability

Even simple systems fail in production. We want to understand how you would operate this service.
Add minimal observability to your API and explain your reasoning.

## Requirements

- Add basic logging to the application.
- Add minimal observability that would help diagnose production issues.
- In your README, include a short section covering:
- What key signals you would monitor in production
- What metrics or logs would indicate a problem
- How you would approach debugging a latency spike under load
- Keep the implementation lightweight and pragmatic.
  We are evaluating
- Operational thinking
- Awareness of production failure modes
- Structured debugging approach
- Ability to balance simplicity with usefulness

## Submission

Please include:

- Go source code
- Dockerfile
- README containing:
- How to build and run
- How to run tests
- Key design decisions
- Concurrency strategy
- Security assessment
- AI usage disclosure
  Submit your solution as a zip file.

## What We Care About

We value:

- Correctness over cleverness
- Clear thinking over framework complexity
- Production awareness over theoretical perfection
- Pragmatic trade-offs
- Clean communication
  We do not expect a perfect system. We expect thoughtful engineering.
  Happy coding and save the currywurst
