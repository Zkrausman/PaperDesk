const photoID=/^[a-f0-9]{64}$/;
const cleanIDs=ids=>[...new Set((ids||[]).filter(id=>typeof id==="string"&&photoID.test(id)))].slice(0,32);
export function normalizeCuration(c){return {favorites:cleanIDs(c?.favorites),albums:(c?.albums||[]).map(a=>({id:a.id,name:a.name,photoIds:cleanIDs(a.photoIds)}))};}
export function toggleFavorite(c,id){
 if(!photoID.test(id))throw Error("Invalid photo.");
 const n=normalizeCuration(c);if(n.favorites.length>=32&&!n.favorites.includes(id))throw Error("Favorites collection is full.");n.favorites=n.favorites.includes(id)?n.favorites.filter(x=>x!==id):cleanIDs([...n.favorites,id]);return n;
}
export function albumNameOK(c,name,ignore=""){
 name=name.trim();return !!name&&Array.from(name).length<=32&&!/[\u0000-\u001f\u007f-\u009f\ufffe\uffff]/u.test(name)&&!c.albums.some(a=>a.id!==ignore&&a.name.trim().toLowerCase()===name.toLowerCase());
}
export function collectionIDs(c,filter,available){
 const have=new Set(available),selected=filter==="favorites"?c.favorites:filter.startsWith("album:")?c.albums.find(a=>a.id===filter.slice(6))?.photoIds||[]:available;
 return cleanIDs(selected).filter(id=>have.has(id));
}
