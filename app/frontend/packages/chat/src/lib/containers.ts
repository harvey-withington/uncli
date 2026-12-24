// A provider's sign-in for containers has an id of its own beside its CLI's
// on the PC (internal/app/guest_signin.go): signIn, submitLoginCode and the
// rest take either.
export const inContainers = (provider: string) => `${provider}@containers`
