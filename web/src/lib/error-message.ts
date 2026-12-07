/** An error's message for the user, or a generic one when it has none. */
export function errorMessage(err: unknown): string {
  return err instanceof Error && err.message
    ? err.message
    : "Something went wrong. Try again.";
}
