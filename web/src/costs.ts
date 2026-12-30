import type { Service, State } from './types'

/** The service with this ID, if it is one that charges. */
export const payee = (s: State, id?: string) => s.prefs.services.find((x) => x.id === id && !x.own)

/** Who pays, to go after a number of things. */
export const chargedBy = (x: Service) => (x.plan ? `counted towards your ${x.name} plan` : `charged by ${x.name}`)
/** The same as a sentence, without the full stop. */
export const chargesFor = (x: Service, what: string) => (x.plan ? `Every ${what} counts towards your ${x.name} plan` : `${x.name} charges for every ${what}`)
/** What it costs to have a picture looked at. */
export const checksCost = (x: Service) => (x.onlyFree ? `${x.name} checks for free, up to a number of requests a day` : chargesFor(x, 'check'))
