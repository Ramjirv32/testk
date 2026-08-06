// const a =[
//     {
//         title:"ramji",
//         id:1
//     },
//       {
//         title:"k",
//         id:5
//     },  {
//         title:"fg",
//         id:4
//     },  {
//         title:"ffe",
//         id:7
//     },
// ]
// console.log("before \n" +a);

// a.sort(
//     (a,b)=> a.title.localeCompare(b.title)
// )

// console.log(a);\\

const arr1 = [1,2,3,4,5];
const arr2 = [1,[2,[3,4]],5,0];

const ans =arr2.flat(Infinity)




const c= ans.every(
    (i,ind)=>i==arr1[ind]

)

if(c){
    console.log("equal");
}else{
    console.log("notequal")
}






