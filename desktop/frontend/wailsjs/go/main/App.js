export function AssetBase() { return window['go']['main']['App']['AssetBase'](); }
export function ServerURL() { return window['go']['main']['App']['ServerURL'](); }
export function AdminStatus() { return window['go']['main']['App']['AdminStatus'](); }
export function AdminSetup(password) { return window['go']['main']['App']['AdminSetup'](password); }
export function AdminLogin(password) { return window['go']['main']['App']['AdminLogin'](password); }
export function Login(login, password) { return window['go']['main']['App']['Login'](login, password); }
export function AdminLogout() { return window['go']['main']['App']['AdminLogout'](); }
export function ListOrders(query, status, assignee, limit, offset) { return window['go']['main']['App']['ListOrders'](query, status, assignee, limit, offset); }
export function ListOrdersSorted(query, status, assignee, sort, dir, limit, offset) { return window['go']['main']['App']['ListOrdersSorted'](query, status, assignee, sort, dir, limit, offset); }
export function ListChats(query, assignee, limit, offset) { return window['go']['main']['App']['ListChats'](query, assignee, limit, offset); }
export function MarkChatRead(id) { return window['go']['main']['App']['MarkChatRead'](id); }
export function DeleteOrderPhoto(id, photoId) { return window['go']['main']['App']['DeleteOrderPhoto'](id, photoId); }
export function UndoStatus(id) { return window['go']['main']['App']['UndoStatus'](id); }
export function CreateOrder(input, filename, contentBase64) { return window['go']['main']['App']['CreateOrder'](input, filename, contentBase64); }
export function GetOrder(id) { return window['go']['main']['App']['GetOrder'](id); }
export function SetStatus(id, status) { return window['go']['main']['App']['SetStatus'](id, status); }
export function SetPrice(id, diagnosis, repair) { return window['go']['main']['App']['SetPrice'](id, diagnosis, repair); }
export function ConfirmInPerson(id) { return window['go']['main']['App']['ConfirmInPerson'](id); }
export function AssignOrder(id, userId) { return window['go']['main']['App']['AssignOrder'](id, userId); }
export function Messages(id) { return window['go']['main']['App']['Messages'](id); }
export function PostMessage(id, body) { return window['go']['main']['App']['PostMessage'](id, body); }
export function Settings() { return window['go']['main']['App']['Settings'](); }
export function SaveSettings(name, color, address) { return window['go']['main']['App']['SaveSettings'](name, color, address); }
export function Reviews() { return window['go']['main']['App']['Reviews'](); }
export function AddReview(name, body, stars, orderId) { return window['go']['main']['App']['AddReview'](name, body, stars, orderId); }
export function LinkReview(id, orderId) { return window['go']['main']['App']['LinkReview'](id, orderId); }
export function PublishReview(id, published) { return window['go']['main']['App']['PublishReview'](id, published); }
export function MasterStats(from, to) { return window['go']['main']['App']['MasterStats'](from, to); }
export function Images() { return window['go']['main']['App']['Images'](); }
export function UploadOrderPhoto(id, filename, contentBase64) { return window['go']['main']['App']['UploadOrderPhoto'](id, filename, contentBase64); }
export function UploadLogo(filename, contentBase64) { return window['go']['main']['App']['UploadLogo'](filename, contentBase64); }
export function ResetLogo() { return window['go']['main']['App']['ResetLogo'](); }
export function UploadSiteImage(kind, label, filename, contentBase64) { return window['go']['main']['App']['UploadSiteImage'](kind, label, filename, contentBase64); }
export function DeleteImage(id) { return window['go']['main']['App']['DeleteImage'](id); }
export function Workers() { return window['go']['main']['App']['Workers'](); }
export function CreateWorker(login, name, password) { return window['go']['main']['App']['CreateWorker'](login, name, password); }
export function UpdateWorker(id, login, name, blocked) { return window['go']['main']['App']['UpdateWorker'](id, login, name, blocked); }
export function ResetWorkerPassword(id, password) { return window['go']['main']['App']['ResetWorkerPassword'](id, password); }
export function DeleteWorker(id) { return window['go']['main']['App']['DeleteWorker'](id); }
export function SupportChats() { return window['go']['main']['App']['SupportChats'](); }
export function SupportMessages(id) { return window['go']['main']['App']['SupportMessages'](id); }
export function PostSupportMessage(id, body) { return window['go']['main']['App']['PostSupportMessage'](id, body); }
export function ConnectionStatus() { return window['go']['main']['App']['ConnectionStatus'](); }
export function RetryConnection() { return window['go']['main']['App']['RetryConnection'](); }
export function ConnectionSettings() { return window['go']['main']['App']['ConnectionSettings'](); }
export function SaveConnectionSettings(host, port, user, password, name, serverUrl) { return window['go']['main']['App']['SaveConnectionSettings'](host, port, user, password, name, serverUrl); }
export function PickAndUploadLogo() { return window['go']['main']['App']['PickAndUploadLogo'](); }
export function CreateDatabase() { return window['go']['main']['App']['CreateDatabase'](); }
