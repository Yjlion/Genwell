import type { Book } from './characters/Lorebook'
export type Settings = { width: number; height: number; steps: number; cfg: number; guidance?: number; sampler?: string; scheduler?: string }
export type Override = { steps?: number; cfg?: number; guidance?: number; sampler?: string; scheduler?: string; side?: number }
export type Profile = { id: string; name: string; examples: string; style: string; side: number; steps: number; cfg: number; guidance: number; edits: boolean; wordsOnly: boolean; fast: boolean; oneStep: boolean; maxSide: number }
export type Caps = {
  kind: string; version: string; image: boolean; text: boolean; vision: boolean; context: number; hear: boolean; transcribe: boolean; speak: boolean; search: boolean; admin: number; upscaler: boolean; imageModel: string; textModel: string
  talkModel?: string; eyeModel?: string // for chat replies and for pictures, if not textModel
  models?: string[]; textModels?: string[]; blind?: string[]; adult?: string[]; subscribed?: boolean; unsure?: boolean; samplers: { name: string; aliases: string[] | null }[] | null; schedulers: string[] | null; loras?: string[]
}
export type Conn = {
  status: 'connecting' | 'loading' | 'online' | 'offline' | 'password' | 'error'; url: string; error?: string; caps: Caps
  detection: { family: string; fast: boolean; source: string }; profile: Profile; auto: Settings; active: Settings; override: Override
  why: string; negative: string; usesNegative: boolean; askKind: boolean
  service?: string // the paid service that draws, instead of url
  thinker?: { service: string; name: string; model: string; talk?: string; eye?: string; models?: string[]; blind?: string[]; adult?: string[]; subscribed?: boolean; unsure?: boolean; error?: string } // writes and checks, if that is not left to whatever draws
  speaker?: { service: string; name: string; voice: string; voices?: string[]; ear: string; ears?: string[]; error?: string } // reads aloud and takes dictation, if that is not left to koboldcpp
}
/** A service that needs a key, and what was chosen for it. plan: requests count towards a plan. passes: it hands them to other companies. free: it has free models too. offer: it has a subscription that includes some text models. */
export type Service = {
  id: string; name: string; known?: string; regions?: { id: string; name: string }[]; plan?: boolean; passes?: boolean; free?: boolean; speech?: boolean; offer?: boolean
  own?: boolean; address?: string; sees?: boolean // a text server of the person's own
  ok: boolean; hasKey: boolean; kept: boolean; region: string; imageModel: string; chatModel: string
  onlyFree: boolean; freeSpeech: boolean; included: boolean // chosen by the person
}
export type Me = { name: string; about: string }
export type Persona = Me & { id: string }
export type Box = { left: number; top: number; right: number; bottom: number }
export type Issue = { problem: string; kind: string; severity: string; confidence: string; local: boolean; box: Box }
export type Proposal = {
  kind: 'edit' | 'area' | 'reprompt' | 'redraw'; why: string; instruction?: string; box?: Box; areaPrompt?: string
  prompt?: string; negative?: string; change?: string; newSeed?: boolean
}
export type Check = { status: 'done' | 'failed'; error?: string; summary?: string; issues: Issue[]; proposal?: Proposal }
export type Picture = {
  id: string; file: string; created: string; app?: string; owner?: string; batch: string; index: number; mode: string; title: string; request: string
  prompt: string; negative: string; seed: number; settings: Settings; model: string; parent?: string; fixKind?: string; fixNote?: string; check?: Check; favourite?: boolean
  extended?: { left: number; top: number; right: number; bottom: number }; collections?: string[]
}
export type Job = {
  id: string; kind: 'image' | 'check' | 'fix'; app?: string; owner?: string; batch: string; index: number; title: string; prompt: string
  status: 'queued' | 'running' | 'failed' | 'paused'; error?: string; imageId?: string; width: number; height: number
  progress?: { fraction: number; step: number; steps: number; eta: number; note?: string; preview?: string }
}
/** A job that is over. picture is what it made or looked at. */
export type Done = Omit<Job, 'status' | 'progress'> & { status: 'done' | 'failed' | 'stopped'; picture?: string; ended: string }
export type Prefs = { url: string; recent: string[]; remember: boolean; hasPassword: boolean; hordeOK: boolean; autoCheck: boolean; autoFix: boolean; openTab: boolean; rightAway: boolean; quitOnClose: boolean; services: Service[]; app: string; me: Me; personas: Persona[]; theme: Theme; showAdult: boolean }
/** Empty = like the system. */
export type Theme = '' | 'light' | 'dark'
export type State = {
  version: string; dataDir: string; dataNote: string; families: Profile[]; conn: Conn; prefs: Prefs; jobs: Job[]; done: Done[]; images: Picture[]; draft: unknown; tray: boolean
  characters: Character[]; chats: ChatInfo[]; comics: ComicInfo[]; replies: Reply[]; trash: Binned[]; costs: Costs; collections: Collection[]
}
export type Collection = { id: string; name: string }
type Spent = { dollars: number; requests: number; unknown?: number }
/** What services charged, by service. limit is in dollars a day, 0 for none. */
export type Costs = { today: Record<string, Spent>; month: Record<string, Spent>; limit: number; reached: boolean }
/** Something in the trash. count is of pictures, messages or pages. */
export type Binned = { id: string; kind: 'pictures' | 'character' | 'chat' | 'comic' | 'messages'; title: string; count?: number; app?: string; deleted: string; size: number; picture?: boolean }
export type Character = {
  id: string; created: string; updated: string; idea?: string; name: string; about: string; personality: string; scenario: string; greeting: string
  greetings?: string[]; examples: string; look: string; style?: string; avatar?: string; voice?: string; matched?: Record<string, string> // voices Genwell chose, by speech model
  extra?: { character_book?: Book }; book?: Book | null // the rest of a card, and its lorebook as edited here
}
export type ChatInfo = {
  id: string; kind?: 'assistant'; title: string; instructions?: string; members: string[]; names: Record<string, string>; scenario: string; takeTurns: boolean; style: string
  memory: string; ownMemory: boolean; upto: string; created: string; updated: string
  persona?: string; length?: '' | 'short' | 'long'; mood?: '' | 'calm' | 'creative'; note?: string
  book?: Book | null; autoLore?: boolean // the lorebook of this chat, and whether Genwell adds to it
}
/** Something added to a message. said is what a sound says, once it was written down. */
export type Attachment = { id: string; name: string; kind: 'picture' | 'sound' | 'file'; size: number; said?: string; heard?: boolean }
export type Message = {
  id: string; who: string; texts: string[]; at: number; picture?: boolean; created: string
  files?: Attachment[]; draw?: boolean; web?: boolean; query?: string; found?: { title: string; url: string; text: string }[]; note?: string; lore?: string[]
}
export type Chat = ChatInfo & { messages: Message[] }
/** A message that is being written. */
export type Reply = { chat: string; who: string; message?: string; text: string; step?: string }
export type ComicInfo = { id: string; title: string; pages: number; cover?: string; rev: number; created: string; updated: string }
export type Item = { title: string; prompt: string }
export type Shape = 'square' | 'portrait' | 'landscape' | 'wide'
export type Mode = 'single' | 'variations' | 'sequence'
