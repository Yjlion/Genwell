import type { Service } from './types'

/** Who pays, to go after a number of things. */
export const chargedBy = (x: Service) => (x.plan ? `counted towards your ${x.name} plan` : `charged by ${x.name}`)
/** The same as a sentence, without the full stop. */
export const chargesFor = (x: Service, what: string) => (x.plan ? `Every ${what} counts towards your ${x.name} plan` : `${x.name} charges for every ${what}`)
